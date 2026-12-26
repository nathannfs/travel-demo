package itinerary

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/trip"
)

// open returns the repositories over a new database with two trips.
func open(t *testing.T) (r *Repo, trips *trip.Repo, one, other string) {
	t.Helper()
	d, err := db.Create(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	trips = trip.NewRepo(d, time.Now)
	create := func(name string) string {
		id, err := trips.Create(t.Context(), trip.Trip{Name: name, Destinations: []string{"Lisboa"}, StartsOn: br.Date{Y: 2027, M: 3, D: 10}, EndsOn: br.Date{Y: 2027, M: 3, D: 20}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	return NewRepo(d, time.Now), trips, create("one"), create("other")
}

func person(t *testing.T, r *Repo, tripID, name string) string {
	t.Helper()
	id, err := r.CreateParticipant(t.Context(), Participant{TripID: tripID, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func dinner(tripID, payer string, sharers ...string) Expense {
	return Expense{TripID: tripID, Day: br.Date{Y: 2027, M: 3, D: 11}, Description: "Jantar", Category: "food", Currency: "EUR", Rate: "6.12",
		Amount: 9640, AmountBRL: 58997, PaidBy: payer, SharedWith: sharers}
}

func TestItemsComeInTheOrderTheyHappen(t *testing.T) {
	r, _, id, _ := open(t)
	for _, it := range []Item{
		{Title: "second", Start: "2027-03-10T10:30", StartTZ: "Europe/Lisbon"},    // 10:30 UTC
		{Title: "third", Start: "2027-03-10T08:00", StartTZ: "America/Sao_Paulo"}, // 11:00 UTC
		{Title: "first", Start: "2027-03-10T11:00", StartTZ: "Europe/Madrid"},     // 10:00 UTC
	} {
		it.TripID, it.Kind = id, "tour"
		if _, err := r.CreateItem(t.Context(), it); err != nil {
			t.Fatal(err)
		}
	}
	items, err := r.Items(t.Context(), id)
	if err != nil || len(items) != 3 || items[0].Title != "first" || items[1].Title != "second" || items[2].Title != "third" {
		t.Errorf("%+v %v", items, err)
	}
}

func TestExpenseRoundTrip(t *testing.T) {
	r, _, id, _ := open(t)
	a, b := person(t, r, id, "Ana"), person(t, r, id, "Bruno")
	x := dinner(id, a, a, b)
	var err error
	if x.ID, err = r.CreateExpense(t.Context(), x); err != nil {
		t.Fatal(err)
	}
	x.Description, x.SharedWith = "Almoço", []string{b}
	if err := r.UpdateExpense(t.Context(), x); err != nil {
		t.Fatal(err)
	}
	one, err := r.Expense(t.Context(), id, x.ID)
	if err != nil || one.Description != "Almoço" || !slices.Equal(one.SharedWith, []string{b}) || one.Day != x.Day {
		t.Errorf("%+v %v", one, err)
	}
	all, err := r.Expenses(t.Context(), id)
	if err != nil || len(all) != 1 || !slices.Equal(all[0].SharedWith, []string{b}) {
		t.Errorf("%+v %v", all, err)
	}
}

func TestNothingCrossesFromOneTripToAnother(t *testing.T) {
	r, _, one, other := open(t)
	a, stranger := person(t, r, one, "Ana"), person(t, r, other, "Zé")
	if _, err := r.CreateExpense(t.Context(), dinner(one, a, a, stranger)); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("shared with somebody of another trip: %v", err)
	}
	if _, err := r.CreateExpense(t.Context(), dinner(one, stranger, a)); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("paid by somebody of another trip: %v", err)
	}
	if all, _ := r.Expenses(t.Context(), one); len(all) != 0 {
		t.Errorf("half an expense was stored: %+v", all)
	}
	id, err := r.CreateExpense(t.Context(), dinner(one, a, a))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Expense(t.Context(), other, id); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("read through another trip: %v", err)
	}
	if err := r.DeleteExpense(t.Context(), other, id); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("deleted through another trip: %v", err)
	}
	if err := r.DeleteParticipant(t.Context(), other, a); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("person deleted through another trip: %v", err)
	}
}

func TestPeople(t *testing.T) {
	r, trips, id, _ := open(t)
	a, b, c := person(t, r, id, "Ana"), person(t, r, id, "Bruno"), person(t, r, id, "Carla")
	if _, err := r.CreateParticipant(t.Context(), Participant{TripID: id, Name: "Ana"}); !errors.Is(err, db.ErrDuplicate) {
		t.Errorf("repeated name: %v", err)
	}
	if _, err := r.CreateExpense(t.Context(), dinner(id, a, b)); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"payer": a, "sharer": b} {
		if err := r.DeleteParticipant(t.Context(), id, p); !errors.Is(err, db.ErrInUse) {
			t.Errorf("%s deleted: %v", name, err)
		}
	}
	if err := r.DeleteParticipant(t.Context(), id, c); err != nil {
		t.Errorf("somebody without expenses: %v", err)
	}
	if err := trips.Delete(t.Context(), id); err != nil {
		t.Errorf("a trip goes with everything in it: %v", err)
	}
	if people, _ := r.Participants(t.Context(), id); len(people) != 0 {
		t.Errorf("left behind: %+v", people)
	}
}

func TestCaps(t *testing.T) {
	r, _, id, _ := open(t)
	for i := range 20 {
		person(t, r, id, string(rune('a'+i)))
	}
	if _, err := r.CreateParticipant(t.Context(), Participant{TripID: id, Name: "one more"}); !errors.Is(err, db.ErrFull) {
		t.Errorf("person 21: %v", err)
	}
}
