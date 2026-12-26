package demo

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/nathannfs/travel-hub/internal/itinerary"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newPool(t *testing.T, l Limits) (*Pool, *clock) {
	t.Helper()
	c := &clock{time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)}
	p, err := NewPool(t.TempDir(), l, c.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p, c
}

var roomy = Limits{Copies: 10, PerIP: 10, Idle: 30 * time.Minute, Evicting: 5 * time.Minute}

func create(t *testing.T, p *Pool, ip string) string {
	t.Helper()
	id, err := p.Create(t.Context(), ip)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func alive(p *Pool, id string) bool {
	_, leave, ok := p.Enter(id)
	if ok {
		leave()
	}
	return ok
}

func files(t *testing.T, p *Pool) int {
	t.Helper()
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestVisitorsNeverSeeEachOther(t *testing.T) {
	p, _ := newPool(t, roomy)
	a, leaveA, _ := p.Enter(create(t, p, "1"))
	defer leaveA()
	b, leaveB, _ := p.Enter(create(t, p, "2"))
	defer leaveB()
	mine, err := a.Trips.List(t.Context())
	if err != nil || len(mine) != len(samples) {
		t.Fatalf("samples: %+v %v", mine, err)
	}
	for _, v := range mine {
		if err := a.Trips.Delete(t.Context(), v.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Trips.Get(t.Context(), v.ID); err == nil {
			t.Error("an id of one visitor opened something of another")
		}
	}
	if theirs, _ := b.Trips.List(t.Context()); len(theirs) != len(samples) {
		t.Errorf("one visitor deleted the trips of another: %+v", theirs)
	}
}

func TestSampleIsInTheFutureAndNeedsSettling(t *testing.T) {
	p, c := newPool(t, roomy)
	mine, leave, _ := p.Enter(create(t, p, "1"))
	defer leave()
	trips, _ := mine.Trips.List(t.Context())
	if !trips[0].StartsOn.Before(trips[0].EndsOn) || trips[0].StartsOn.String() < c.t.Format("2006-01-02") {
		t.Errorf("first trip: %+v", trips[0])
	}
	expenses, _ := mine.Itinerary.Expenses(t.Context(), trips[0].ID)
	people, _ := mine.Itinerary.Participants(t.Context(), trips[0].ID)
	if got := itinerary.Settle(itinerary.Balances(people, expenses)); len(got) == 0 {
		t.Error("the sample shows no payment")
	}
}

func TestCopiesExpireAndLeaveNoFile(t *testing.T) {
	p, c := newPool(t, roomy)
	old, used := create(t, p, "1"), create(t, p, "1")
	c.t = c.t.Add(20 * time.Minute)
	if !alive(p, used) {
		t.Fatal("expired too early")
	}
	c.t = c.t.Add(10 * time.Minute)
	if alive(p, old) {
		t.Error("expired copy still opens before the purge")
	}
	if n := p.Purge(); n != 1 || p.Len() != 1 || files(t, p) != 1 {
		t.Errorf("purged %d, live %d, files %d", n, p.Len(), files(t, p))
	}
	if !alive(p, used) || alive(p, "guess") {
		t.Error("wrong copy")
	}
}

func TestFullPoolOnlyTakesIdleCopies(t *testing.T) {
	p, c := newPool(t, Limits{Copies: 2, PerIP: 2, Idle: 30 * time.Minute, Evicting: 5 * time.Minute})
	first, second := create(t, p, "1"), create(t, p, "2")
	if _, err := p.Create(t.Context(), "3"); !errors.Is(err, ErrBusy) {
		t.Errorf("took the copy of somebody using it: %v", err)
	}
	c.t = c.t.Add(4 * time.Minute)
	alive(p, first)
	c.t = c.t.Add(2 * time.Minute)
	create(t, p, "3")
	if !alive(p, first) || alive(p, second) || files(t, p) != 2 {
		t.Error("the idle one should have left")
	}
}

func TestOneAddressCannotTakeEverything(t *testing.T) {
	p, c := newPool(t, Limits{Copies: 10, PerIP: 2, Idle: 30 * time.Minute, Evicting: 5 * time.Minute})
	other := create(t, p, "other")
	first := create(t, p, "greedy")
	for range 5 {
		c.t = c.t.Add(time.Second)
		create(t, p, "greedy")
	}
	if p.Len() != 3 || alive(p, first) || !alive(p, other) {
		t.Errorf("%d copies", p.Len())
	}
}

func TestCopyInUseIsNeverDeleted(t *testing.T) {
	p, c := newPool(t, Limits{Copies: 1, PerIP: 1, Idle: time.Minute, Evicting: 0})
	id := create(t, p, "1")
	mine, leave, _ := p.Enter(id)
	c.t = c.t.Add(time.Hour)
	p.Delete(id)
	if _, err := p.Create(t.Context(), "1"); p.Purge() != 0 || !errors.Is(err, ErrBusy) {
		t.Errorf("deleted under a running request: %v", err)
	}
	if _, err := mine.Trips.List(t.Context()); err != nil {
		t.Error(err)
	}
	leave()
	if p.Purge() != 1 || files(t, p) != 0 {
		t.Error("should leave once the request ends")
	}
}

func TestManyAtOnce(t *testing.T) {
	p, _ := newPool(t, Limits{Copies: 5, PerIP: 5, Idle: time.Hour, Evicting: 0})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			id, err := p.Create(t.Context(), "1")
			if err != nil {
				return
			}
			if c, leave, ok := p.Enter(id); ok {
				defer leave()
				if _, err := c.Trips.List(t.Context()); err != nil {
					t.Error(err)
				}
			}
			p.Purge()
		})
	}
	wg.Wait()
	if p.Len() > 5 || files(t, p) != p.Len() {
		t.Errorf("%d copies, %d files", p.Len(), files(t, p))
	}
}
