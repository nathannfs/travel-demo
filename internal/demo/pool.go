// Package demo gives every visitor a private, temporary copy of the app.
//
// There is no sign-up, and nobody sees what somebody else typed: a random cookie leads to a
// SQLite file of its own, which disappears after a while without use.
package demo

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
)

// ErrBusy means every copy is being used right now.
var ErrBusy = errors.New("no room for another copy")

// Limits of the pool.
type Limits struct {
	Copies   int           // at the same time
	PerIP    int           // a new one beyond this replaces the oldest of the same address
	Idle     time.Duration // without use, a copy is deleted
	Evicting time.Duration // when full, only a copy idle for this long gives way to a new visitor
}

// Copy is one visitor's data.
type Copy struct {
	Trips     *trip.Repo
	Itinerary *itinerary.Repo

	ip       string
	path     string
	db       *sql.DB
	lastUsed time.Time
	inUse    int // requests running now; such a copy is never deleted
}

// Pool holds the live copies.
type Pool struct {
	dir    string
	limits Limits
	now    func() time.Time

	mu     sync.Mutex
	copies map[string]*Copy
}

// NewPool keeps its files in a new directory inside parent.
func NewPool(parent string, limits Limits, now func() time.Time) (*Pool, error) {
	dir, err := os.MkdirTemp(parent, "travelhub-")
	if err != nil {
		return nil, err
	}
	return &Pool{dir: dir, limits: limits, now: now, copies: map[string]*Copy{}}, nil
}

// Create makes a copy with the sample trips and returns the secret that opens it.
func (p *Pool) Create(ctx context.Context, ip string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.makeRoom(ip); err != nil {
		return "", err
	}
	path := filepath.Join(p.dir, rand.Text()+".db")
	d, err := db.Create(ctx, path)
	if err != nil {
		os.Remove(path)
		return "", err
	}
	c := &Copy{Trips: trip.NewRepo(d, p.now), Itinerary: itinerary.NewRepo(d, p.now), ip: ip, path: path, db: d, lastUsed: p.now()}
	if err := seed(ctx, c, p.now()); err != nil {
		c.remove()
		return "", err
	}
	id := rand.Text()
	p.copies[id] = c
	return id, nil
}

// makeRoom deletes the least recently used copy of a greedy address, or of anybody when the pool is full.
func (p *Pool) makeRoom(ip string) error {
	sameIP := func(c *Copy) bool { return c.ip == ip }
	if n := p.count(sameIP); n >= p.limits.PerIP && !p.evict(sameIP) {
		return ErrBusy
	}
	idle := func(c *Copy) bool { return p.now().Sub(c.lastUsed) >= p.limits.Evicting }
	if len(p.copies) >= p.limits.Copies && !p.evict(idle) {
		return ErrBusy
	}
	return nil
}

func (p *Pool) count(match func(*Copy) bool) int {
	n := 0
	for _, c := range p.copies {
		if match(c) {
			n++
		}
	}
	return n
}

func (p *Pool) evict(match func(*Copy) bool) bool {
	oldest := ""
	for id, c := range p.copies {
		if c.inUse > 0 || !match(c) {
			continue
		}
		if oldest == "" || cmp.Compare(c.lastUsed.UnixNano(), p.copies[oldest].lastUsed.UnixNano()) < 0 {
			oldest = id
		}
	}
	if oldest == "" {
		return false
	}
	p.drop(oldest)
	return true
}

// Enter opens a visitor's copy for one request. Call leave when the request ends.
func (p *Pool) Enter(id string) (c *Copy, leave func(), ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok = p.copies[id]
	if !ok || p.expired(c) {
		return nil, nil, false
	}
	c.lastUsed = p.now()
	c.inUse++
	return c, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		c.inUse--
	}, true
}

// Delete throws a copy away, unless a request is still using it (then it expires by itself).
func (p *Pool) Delete(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.copies[id]; ok && c.inUse == 0 {
		p.drop(id)
	}
}

func (p *Pool) expired(c *Copy) bool { return c.inUse == 0 && p.now().Sub(c.lastUsed) >= p.limits.Idle }

// Purge deletes the expired copies and returns how many there were.
func (p *Pool) Purge() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for id, c := range p.copies {
		if p.expired(c) {
			p.drop(id)
			n++
		}
	}
	return n
}

// Len is the number of live copies.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.copies)
}

func (p *Pool) drop(id string) {
	p.copies[id].remove()
	delete(p.copies, id)
}

func (c *Copy) remove() {
	if err := errors.Join(c.db.Close(), os.Remove(c.path)); err != nil {
		slog.Error("delete copy", "err", err)
	}
}

// Close deletes everything.
func (p *Pool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id := range p.copies {
		p.drop(id)
	}
	return os.RemoveAll(p.dir)
}
