package itinerary

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
)

func flight() Item {
	return Item{Kind: "flight", Title: "GRU → LIS", Start: "2027-03-10T22:20", StartTZ: "America/Sao_Paulo", End: "2027-03-11T12:05", EndTZ: "Europe/Lisbon"}
}

func TestDurationCountsTheTimeZones(t *testing.T) {
	if d := flight().Duration(); d != 10*time.Hour+45*time.Minute {
		t.Errorf("winter in Lisbon (UTC+0): %v", d)
	}
	summer := flight()
	summer.Start, summer.End = "2027-07-10T22:20", "2027-07-11T12:05"
	if d := summer.Duration(); d != 9*time.Hour+45*time.Minute {
		t.Errorf("summer in Lisbon (UTC+1): %v", d)
	}
}

func TestItemValidate(t *testing.T) {
	ok := flight()
	if e := ok.Validate(); len(e) > 0 {
		t.Fatal(e)
	}
	// 20:30 in São Paulo to 23:00 of the same day in Lisbon: later on paper only if one forgets the zones
	backwards := flight()
	backwards.Start, backwards.End = "2027-03-10T20:30", "2027-03-10T23:00"
	if e := backwards.Validate(); e["end_day"] == "" {
		t.Error("an end before the start passed")
	}
	for field, change := range map[string]func(*Item){
		"kind":      func(i *Item) { i.Kind = "boat" },
		"title":     func(i *Item) { i.Title = "  " },
		"start_day": func(i *Item) { i.Start = "?" },
		"end_day":   func(i *Item) { i.End = "2027-02-30T10:00" },
		"start_tz":  func(i *Item) { i.StartTZ = "../../etc/passwd" },
		"end_tz":    func(i *Item) { i.EndTZ = "Local" },
		"link":      func(i *Item) { i.Link = "javascript:alert(1)" },
		"notes":     func(i *Item) { i.Notes = strings.Repeat("a", 1001) },
	} {
		it := flight()
		change(&it)
		if e := it.Validate(); e[field] == "" || len(e) != 1 {
			t.Errorf("%s: %v", field, e)
		}
	}
}

func TestEveryZoneLoads(t *testing.T) {
	for _, z := range Zones() {
		if _, err := time.LoadLocation(z); err != nil || ZoneLabel(z) == "" {
			t.Errorf("%s: %v", z, err)
		}
	}
}

func TestRouteLinkEscapes(t *testing.T) {
	it := Item{Location: "Rua A & B", Destination: "Praça #1"}
	if got := it.RouteLink(); !strings.Contains(got, "origin=Rua+A+%26+B") || !strings.Contains(got, "destination=Pra%C3%A7a+%231") {
		t.Error(got)
	}
	if (Item{Location: "só um lado"}).RouteLink() != "" {
		t.Error("a route needs both ends")
	}
}

func TestToBRLIsExact(t *testing.T) {
	for _, c := range []struct {
		amount int64
		rate   string
		want   int64
	}{
		{9640, "6.12", 58997}, // 589.968
		{1, "0.5", 1},         // half a cent goes up
		{1, "0.499999", 0},
		{110, "1.15", 127}, // 126.5; floating point gives 126.49999
		{100, "1", 100},
	} {
		if got, err := ToBRL(c.amount, c.rate); err != nil || got != c.want {
			t.Errorf("%d at %s = %d, %v; want %d", c.amount, c.rate, got, err, c.want)
		}
	}
	for _, rate := range []string{"", "0", "-1", "1/3", "1e9", "1e999999999", "0x10", "1.2.3", "9999999", "NaN"} {
		if v, err := ToBRL(100, rate); err == nil {
			t.Errorf("rate %q passed: %d", rate, v)
		}
	}
}

func TestExpenseValidate(t *testing.T) {
	good := func() Expense {
		return Expense{Day: br.Date{Y: 2027, M: 3, D: 11}, Description: "Jantar", Category: "food", Currency: " eur ", Rate: "6,12", Amount: 9640,
			PaidBy: "a", SharedWith: []string{"b", "a", "b"}}
	}
	x := good()
	if e := x.Validate(); len(e) > 0 {
		t.Fatal(e)
	}
	if x.Currency != "EUR" || x.AmountBRL != 58997 || len(x.SharedWith) != 2 {
		t.Errorf("%+v", x)
	}
	real := good()
	real.Currency, real.Rate = "BRL", ""
	if e := real.Validate(); len(e) > 0 || real.AmountBRL != 9640 {
		t.Errorf("reais need no rate: %v %+v", e, real)
	}
	for field, change := range map[string]func(*Expense){
		"day":         func(x *Expense) { x.Day = br.Date{} },
		"description": func(x *Expense) { x.Description = "" },
		"category":    func(x *Expense) { x.Category = "bribe" },
		"currency":    func(x *Expense) { x.Currency = "EURO" },
		"rate":        func(x *Expense) { x.Rate = "" },
		"amount":      func(x *Expense) { x.Amount, x.Rate = maxBRL, "999999" },
		"paid_by":     func(x *Expense) { x.PaidBy = "" },
		"shared":      func(x *Expense) { x.SharedWith = nil },
	} {
		x := good()
		change(&x)
		if e := x.Validate(); e[field] == "" || len(e) != 1 {
			t.Errorf("%s: %v", field, e)
		}
	}
}

func TestSplitKeepsEveryCent(t *testing.T) {
	got := splitCents(1000, []string{"a", "b", "c"})
	if got["a"] != 334 || got["b"] != 333 || got["c"] != 333 {
		t.Error(got)
	}
}

func TestFamiliesSettleAsOne(t *testing.T) {
	people := []Participant{{ID: "a", Name: "Ana", Family: "Lima"}, {ID: "d", Name: "Davi", Family: "Lima"}, {ID: "b", Name: "Bruno"}, {ID: "c", Name: "Carla"}}
	everybody := []string{"a", "b", "c", "d"}
	got := Settle(Balances(people, []Expense{
		{AmountBRL: 40000, PaidBy: "c", SharedWith: everybody},
		{AmountBRL: 5000, PaidBy: "a", SharedWith: []string{"d"}}, // inside the family: nobody else cares
	}))
	want := []Settlement{{"Família Lima", "Carla", 20000}, {"Bruno", "Carla", 10000}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("%+v", got)
	}
}

func TestNothingToSettleWhenEven(t *testing.T) {
	people := []Participant{{ID: "a", Name: "Ana"}, {ID: "b", Name: "Bruno"}}
	if got := Settle(Balances(people, []Expense{{AmountBRL: 100, PaidBy: "a", SharedWith: []string{"a"}}})); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// Whatever people spend, paying the settlements leaves everybody even, in fewer payments than people.
func TestSettlingAlwaysEndsEven(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		n := 1 + rnd.IntN(8)
		people := make([]Participant, n)
		for i := range people {
			id := string(rune('a' + i))
			people[i] = Participant{ID: id, Name: id}
		}
		var expenses []Expense
		for range rnd.IntN(15) {
			x := Expense{AmountBRL: rnd.Int64N(1_000_000), PaidBy: people[rnd.IntN(n)].ID}
			for _, p := range people {
				if rnd.IntN(2) == 0 {
					x.SharedWith = append(x.SharedWith, p.ID)
				}
			}
			if len(x.SharedWith) > 0 {
				expenses = append(expenses, x)
			}
		}
		left := map[string]int64{}
		for _, b := range Balances(people, expenses) {
			left[b.Participant.Name] = b.Net
		}
		payments := Settle(Balances(people, expenses))
		if len(payments) > n-1 {
			t.Fatalf("%d payments for %d people", len(payments), n)
		}
		for _, p := range payments {
			if p.Amount <= 0 {
				t.Fatalf("payment of %d", p.Amount)
			}
			left[p.From] += p.Amount
			left[p.To] -= p.Amount
		}
		for name, v := range left {
			if v != 0 {
				t.Fatalf("%s still has %d", name, v)
			}
		}
	}
}
