package trip

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/db"
)

func lisbon() Trip {
	return Trip{Name: "Lisboa", Destinations: []string{"Lisboa", "Porto"}, StartsOn: br.Date{Y: 2027, M: 3, D: 10}, EndsOn: br.Date{Y: 2027, M: 3, D: 20}, Budget: 100}
}

func TestValidate(t *testing.T) {
	ok := lisbon()
	if e := ok.Validate(); len(e) > 0 {
		t.Fatal(e)
	}
	for field, change := range map[string]func(*Trip){
		"name":         func(v *Trip) { v.Name = " " },
		"destinations": func(v *Trip) { v.Destinations = nil },
		"starts_on":    func(v *Trip) { v.StartsOn = br.Date{} },
		"ends_on":      func(v *Trip) { v.EndsOn = v.StartsOn.AddDays(-1) },
	} {
		v := lisbon()
		change(&v)
		if e := v.Validate(); e[field] == "" || len(e) != 1 {
			t.Errorf("%s: %v", field, e)
		}
	}
	long := lisbon()
	long.EndsOn = long.StartsOn.AddDays(366)
	if e := long.Validate(); e["ends_on"] == "" {
		t.Error("more than a year passed")
	}
}

func TestStage(t *testing.T) {
	v := lisbon()
	for day, want := range map[int]string{-1: "upcoming", 0: "ongoing", 10: "ongoing", 11: "done"} {
		if got := v.Stage(v.StartsOn.AddDays(day)); got != want {
			t.Errorf("day %d: %s", day, got)
		}
	}
}

func TestRepo(t *testing.T) {
	d, err := db.Create(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	r, ctx := NewRepo(d, time.Now), t.Context()
	v := lisbon()
	if v.ID, err = r.Create(ctx, v); err != nil {
		t.Fatal(err)
	}
	v.Name = "Lisboa e Porto"
	if err := r.Update(ctx, v); err != nil {
		t.Fatal(err)
	}
	got, err := r.Get(ctx, v.ID)
	if err != nil || got.Name != v.Name || len(got.Destinations) != 2 || got.StartsOn != v.StartsOn || got.Budget != 100 {
		t.Errorf("%+v %v", got, err)
	}
	if err := r.Delete(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(ctx, v.ID); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	if err := r.Update(ctx, v); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("update of nothing: %v", err)
	}
	for range 10 {
		if _, err := r.Create(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Create(ctx, v); !errors.Is(err, db.ErrFull) {
		t.Errorf("trip 11: %v", err)
	}
}
