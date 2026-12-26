// Package trip is a trip: where, when and with how much.
package trip

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/cuid"
	"github.com/nathannfs/travel-hub/internal/db"
)

const (
	maxName         = 80
	maxDestinations = 5
	maxDays         = 365
)

// Trip is a trip.
type Trip struct {
	ID           string
	Name         string
	Destinations []string
	StartsOn     br.Date
	EndsOn       br.Date
	Budget       int64 // cents in reais; 0 = no cap
}

// Validate returns errors per form field.
func (t *Trip) Validate() map[string]string {
	e := map[string]string{}
	t.Name = strings.TrimSpace(t.Name)
	if n := utf8.RuneCountInString(t.Name); n < 1 || n > maxName {
		e["name"] = "Dê um nome de até 80 caracteres."
	}
	if len(t.Destinations) < 1 || len(t.Destinations) > maxDestinations {
		e["destinations"] = "Informe de 1 a 5 destinos, separados por vírgula."
	}
	for _, d := range t.Destinations {
		if utf8.RuneCountInString(d) > maxName {
			e["destinations"] = "Use nomes de até 80 caracteres."
		}
	}
	if t.StartsOn.IsZero() {
		e["starts_on"] = "Informe o dia da ida."
	}
	if t.EndsOn.IsZero() {
		e["ends_on"] = "Informe o dia da volta."
	}
	if len(e) == 0 && t.EndsOn.Before(t.StartsOn) {
		e["ends_on"] = "A volta vem depois da ida."
	} else if len(e) == 0 && br.DaysBetween(t.StartsOn, t.EndsOn) > maxDays {
		e["ends_on"] = "Use no máximo um ano de viagem."
	}
	return e
}

// Stage says where the trip is in time: "upcoming", "ongoing" or "done".
func (t Trip) Stage(today br.Date) string {
	switch {
	case today.Before(t.StartsOn):
		return "upcoming"
	case t.EndsOn.Before(today):
		return "done"
	}
	return "ongoing"
}

// Repo stores trips.
type Repo struct {
	db  *sql.DB
	now func() time.Time
}

// NewRepo creates the repository.
func NewRepo(d *sql.DB, now func() time.Time) *Repo { return &Repo{db: d, now: now} }

const columns = `id, name, destinations, starts_on, ends_on, budget`

func scan(row interface{ Scan(...any) error }) (Trip, error) {
	var t Trip
	var destinations, starts, ends string
	if err := row.Scan(&t.ID, &t.Name, &destinations, &starts, &ends, &t.Budget); err != nil {
		return Trip{}, db.Translate(err)
	}
	t.Destinations = strings.Split(destinations, "\n")
	var err error
	if t.StartsOn, err = br.ParseDate(starts); err != nil {
		return Trip{}, err
	}
	t.EndsOn, err = br.ParseDate(ends)
	return t, err
}

// Create stores a validated trip and returns its id.
func (r *Repo) Create(ctx context.Context, t Trip) (string, error) {
	id := cuid.New()
	_, err := r.db.ExecContext(ctx, `INSERT INTO trips (`+columns+`, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, t.Name, strings.Join(t.Destinations, "\n"), t.StartsOn.String(), t.EndsOn.String(), t.Budget, r.now().UTC().Format(time.RFC3339))
	if err != nil {
		return "", db.Translate(err)
	}
	return id, nil
}

// Get reads one trip.
func (r *Repo) Get(ctx context.Context, id string) (Trip, error) {
	return scan(r.db.QueryRowContext(ctx, `SELECT `+columns+` FROM trips WHERE id = ?`, id))
}

// List returns every trip, the latest first.
func (r *Repo) List(ctx context.Context) ([]Trip, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+columns+` FROM trips ORDER BY starts_on DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Trip
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Update saves a validated trip.
func (r *Repo) Update(ctx context.Context, t Trip) error {
	return db.OneRow(r.db.ExecContext(ctx, `UPDATE trips SET name = ?, destinations = ?, starts_on = ?, ends_on = ?, budget = ? WHERE id = ?`,
		t.Name, strings.Join(t.Destinations, "\n"), t.StartsOn.String(), t.EndsOn.String(), t.Budget, t.ID))
}

// Delete removes the trip and everything in it.
func (r *Repo) Delete(ctx context.Context, id string) error {
	return db.OneRow(r.db.ExecContext(ctx, `DELETE FROM trips WHERE id = ?`, id))
}
