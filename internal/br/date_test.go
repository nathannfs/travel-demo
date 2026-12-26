package br

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	d, err := ParseDate("2027-03-10")
	if err != nil || d != (Date{2027, 3, 10}) || d.String() != "2027-03-10" || d.BR() != "10/03/2027" {
		t.Fatalf("ParseData: %+v %v", d, err)
	}
	for _, s := range []string{"2027-02-30", "2027-13-01", "10/03/2027", "", "2027-3-10"} {
		if _, err := ParseDate(s); err == nil {
			t.Errorf("%q should fail", s)
		}
	}
}

func TestDaysBetween(t *testing.T) {
	if n := DaysBetween(Date{2027, 3, 10}, Date{2027, 3, 20}); n != 10 {
		t.Fatalf("10/03→20/03 = %d", n)
	}
	if n := DaysBetween(Date{2026, 12, 30}, Date{2027, 1, 2}); n != 3 {
		t.Fatalf("year rollover = %d", n)
	}
	if d := (Date{2027, 2, 27}).AddDays(2); d != (Date{2027, 3, 1}) {
		t.Fatalf("AddDias = %v", d)
	}
	if !(Date{2027, 3, 1}).Before(Date{2027, 3, 2}) || (Date{2027, 3, 2}).Before(Date{2027, 3, 2}) {
		t.Fatal("Before is wrong")
	}
}

func TestTodaySaoPaulo(t *testing.T) {
	if d := Today(time.Date(2027, 3, 11, 2, 0, 0, 0, time.UTC)); d != (Date{2027, 3, 10}) {
		t.Fatalf("Hoje = %v", d)
	}
}

func TestParseDateInput(t *testing.T) {
	want := Date{2027, 3, 10}
	for _, s := range []string{"10/03/2027", "10/3/2027", " 10/03/2027 ", "10032027", "2027-03-10", "10-03-2027", "10.03.2027"} {
		if d, err := ParseDateInput(s); err != nil || d != want {
			t.Errorf("%q: %v %v", s, d, err)
		}
	}
	for _, s := range []string{"", "31/02/2027", "10/13/2027", "10/03/27", "abc", "1003202", "00/03/2027", "10/03/20270"} {
		if _, err := ParseDateInput(s); err == nil {
			t.Errorf("%q should fail", s)
		}
	}
}
