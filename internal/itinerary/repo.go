package itinerary

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/cuid"
	"github.com/nathannfs/travel-hub/internal/db"
)

// Repo stores items, participants and expenses. Every query also asks for the trip,
// so an id from another trip is simply not found.
type Repo struct {
	db  *sql.DB
	now func() time.Time
}

// NewRepo creates the repository.
func NewRepo(d *sql.DB, now func() time.Time) *Repo { return &Repo{db: d, now: now} }

func (r *Repo) stamp() string { return r.now().UTC().Format(time.RFC3339) }

type scanner interface{ Scan(...any) error }

func collect[T any](rows *sql.Rows, err error, scan func(scanner) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

const itemColumns = `id, trip_id, kind, title, start, start_tz, end_at, end_tz, location, destination, link, notes`

func scanItem(row scanner) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.TripID, &it.Kind, &it.Title, &it.Start, &it.StartTZ, &it.End, &it.EndTZ,
		&it.Location, &it.Destination, &it.Link, &it.Notes)
	return it, db.Translate(err)
}

// CreateItem stores a validated item.
func (r *Repo) CreateItem(ctx context.Context, it Item) (string, error) {
	id := cuid.New()
	_, err := r.db.ExecContext(ctx, `INSERT INTO items (`+itemColumns+`, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, it.TripID, it.Kind, it.Title, it.Start, it.StartTZ, it.End, it.EndTZ, it.Location, it.Destination, it.Link, it.Notes, r.stamp())
	return id, db.Translate(err)
}

// Items of the trip in the order they really happen, whatever the time zone of each one.
func (r *Repo) Items(ctx context.Context, tripID string) ([]Item, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+itemColumns+` FROM items WHERE trip_id = ? ORDER BY rowid`, tripID)
	items, err := collect(rows, err, scanItem)
	slices.SortStableFunc(items, func(a, b Item) int { return a.Moment().Compare(b.Moment()) })
	return items, err
}

// Item reads one item.
func (r *Repo) Item(ctx context.Context, tripID, id string) (Item, error) {
	return scanItem(r.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM items WHERE id = ? AND trip_id = ?`, id, tripID))
}

// UpdateItem saves a validated item.
func (r *Repo) UpdateItem(ctx context.Context, it Item) error {
	return db.OneRow(r.db.ExecContext(ctx, `UPDATE items SET kind = ?, title = ?, start = ?, start_tz = ?, end_at = ?, end_tz = ?,
		location = ?, destination = ?, link = ?, notes = ? WHERE id = ? AND trip_id = ?`,
		it.Kind, it.Title, it.Start, it.StartTZ, it.End, it.EndTZ, it.Location, it.Destination, it.Link, it.Notes, it.ID, it.TripID))
}

// DeleteItem removes one item.
func (r *Repo) DeleteItem(ctx context.Context, tripID, id string) error {
	return db.OneRow(r.db.ExecContext(ctx, `DELETE FROM items WHERE id = ? AND trip_id = ?`, id, tripID))
}

func scanParticipant(row scanner) (Participant, error) {
	var p Participant
	err := row.Scan(&p.ID, &p.TripID, &p.Name, &p.Family)
	return p, db.Translate(err)
}

// CreateParticipant stores a validated participant (ErrDuplicate for a repeated name).
func (r *Repo) CreateParticipant(ctx context.Context, p Participant) (string, error) {
	id := cuid.New()
	_, err := r.db.ExecContext(ctx, `INSERT INTO participants (id, trip_id, name, family, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, p.TripID, p.Name, p.Family, r.stamp())
	return id, db.Translate(err)
}

// Participants of the trip by name.
func (r *Repo) Participants(ctx context.Context, tripID string) ([]Participant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, trip_id, name, family FROM participants WHERE trip_id = ? ORDER BY name COLLATE NOCASE, id`, tripID)
	return collect(rows, err, scanParticipant)
}

// Participant reads one participant.
func (r *Repo) Participant(ctx context.Context, tripID, id string) (Participant, error) {
	return scanParticipant(r.db.QueryRowContext(ctx, `SELECT id, trip_id, name, family FROM participants WHERE id = ? AND trip_id = ?`, id, tripID))
}

// UpdateParticipant saves a validated participant.
func (r *Repo) UpdateParticipant(ctx context.Context, p Participant) error {
	return db.OneRow(r.db.ExecContext(ctx, `UPDATE participants SET name = ?, family = ? WHERE id = ? AND trip_id = ?`, p.Name, p.Family, p.ID, p.TripID))
}

// DeleteParticipant answers ErrInUse for somebody who paid or shares an expense: it would change everybody's balance.
func (r *Repo) DeleteParticipant(ctx context.Context, tripID, id string) error {
	return db.OneRow(r.db.ExecContext(ctx, `DELETE FROM participants WHERE id = ? AND trip_id = ?`, id, tripID))
}

const expenseColumns = `id, trip_id, day, description, category, currency, amount, rate, amount_brl, paid_by`

func scanExpense(row scanner) (Expense, error) {
	var x Expense
	var day string
	if err := row.Scan(&x.ID, &x.TripID, &day, &x.Description, &x.Category, &x.Currency, &x.Amount, &x.Rate, &x.AmountBRL, &x.PaidBy); err != nil {
		return Expense{}, db.Translate(err)
	}
	var err error
	x.Day, err = br.ParseDate(day)
	return x, err
}

// CreateExpense stores a validated expense and its shares together, or nothing.
func (r *Repo) CreateExpense(ctx context.Context, x Expense) (string, error) {
	x.ID = cuid.New()
	return x.ID, db.InTx(ctx, r.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO expenses (`+expenseColumns+`, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			x.ID, x.TripID, x.Day.String(), x.Description, x.Category, x.Currency, x.Amount, x.Rate, x.AmountBRL, x.PaidBy, r.stamp()); err != nil {
			return err
		}
		return saveShares(ctx, tx, x)
	})
}

// UpdateExpense saves a validated expense and replaces its shares.
func (r *Repo) UpdateExpense(ctx context.Context, x Expense) error {
	return db.InTx(ctx, r.db, func(tx *sql.Tx) error {
		if err := db.OneRow(tx.ExecContext(ctx, `UPDATE expenses SET day = ?, description = ?, category = ?, currency = ?, amount = ?, rate = ?,
			amount_brl = ?, paid_by = ? WHERE id = ? AND trip_id = ?`,
			x.Day.String(), x.Description, x.Category, x.Currency, x.Amount, x.Rate, x.AmountBRL, x.PaidBy, x.ID, x.TripID)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM expense_shares WHERE expense_id = ?`, x.ID); err != nil {
			return err
		}
		return saveShares(ctx, tx, x)
	})
}

// saveShares only accepts people of the same trip, the one who paid included.
func saveShares(ctx context.Context, tx *sql.Tx, x Expense) error {
	for _, id := range append([]string{x.PaidBy}, x.SharedWith...) {
		var found int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM participants WHERE id = ? AND trip_id = ?`, id, x.TripID).Scan(&found); err != nil {
			return err
		}
	}
	for _, id := range x.SharedWith {
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_shares (expense_id, participant_id) VALUES (?, ?)`, x.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// Expenses of the trip by day, with their shares.
func (r *Repo) Expenses(ctx context.Context, tripID string) ([]Expense, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+expenseColumns+` FROM expenses WHERE trip_id = ? ORDER BY day, rowid`, tripID)
	expenses, err := collect(rows, err, scanExpense)
	if err != nil {
		return nil, err
	}
	at := make(map[string]*Expense, len(expenses))
	for i := range expenses {
		at[expenses[i].ID] = &expenses[i]
	}
	shares, err := r.db.QueryContext(ctx, `SELECT s.expense_id, s.participant_id FROM expense_shares s
		JOIN expenses e ON e.id = s.expense_id WHERE e.trip_id = ? ORDER BY s.participant_id`, tripID)
	if err != nil {
		return nil, err
	}
	defer shares.Close()
	for shares.Next() {
		var expense, person string
		if err := shares.Scan(&expense, &person); err != nil {
			return nil, err
		}
		at[expense].SharedWith = append(at[expense].SharedWith, person)
	}
	return expenses, shares.Err()
}

// Expense reads one expense with its shares.
func (r *Repo) Expense(ctx context.Context, tripID, id string) (Expense, error) {
	x, err := scanExpense(r.db.QueryRowContext(ctx, `SELECT `+expenseColumns+` FROM expenses WHERE id = ? AND trip_id = ?`, id, tripID))
	if err != nil {
		return Expense{}, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT participant_id FROM expense_shares WHERE expense_id = ? ORDER BY participant_id`, id)
	x.SharedWith, err = collect(rows, err, func(row scanner) (string, error) {
		var person string
		return person, row.Scan(&person)
	})
	return x, err
}

// DeleteExpense removes one expense.
func (r *Repo) DeleteExpense(ctx context.Context, tripID, id string) error {
	return db.OneRow(r.db.ExecContext(ctx, `DELETE FROM expenses WHERE id = ? AND trip_id = ?`, id, tripID))
}
