// Package br reads and writes the Brazilian formats the app uses: civil dates (dd/mm/aaaa)
// in the São Paulo time zone and money in reais (R$ 1.234,56), kept as cents.
package br

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // São Paulo time zone even in an image without zoneinfo
)

// Date is a calendar date, with no time or zone (e.g. the outbound day).
type Date struct{ Y, M, D int }

var saoPauloTZ = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

// ParseDate reads YYYY-MM-DD and rejects impossible dates.
func ParseDate(s string) (Date, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Date{}, fmt.Errorf("invalid date: %q", s)
	}
	return fromTime(t), nil
}

// ParseDateInput reads what a person types: dd/mm/aaaa (also d/m/aaaa, with - or . between, or 8 digits
// ddmmaaaa) or YYYY-MM-DD. The year has 4 digits; impossible dates fail.
func ParseDateInput(s string) (Date, error) {
	s = strings.TrimSpace(s)
	if len(s) == 10 && s[4] == '-' {
		return ParseDate(s)
	}
	var parts []string
	if len(s) == 8 && strings.Trim(s, "0123456789") == "" {
		parts = []string{s[0:2], s[2:4], s[4:8]}
	} else {
		parts = strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' || r == '.' })
	}
	if len(parts) != 3 || len(parts[0]) > 2 || len(parts[1]) > 2 || len(parts[2]) != 4 {
		return Date{}, fmt.Errorf("invalid date: %q", s)
	}
	n := make([]int, 3)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return Date{}, fmt.Errorf("invalid date: %q", s)
		}
		n[i] = v
	}
	return ParseDate(fmt.Sprintf("%04d-%02d-%02d", n[2], n[1], n[0]))
}

func fromTime(t time.Time) Date { return Date{t.Year(), int(t.Month()), t.Day()} }

func (d Date) asTime() time.Time { return time.Date(d.Y, time.Month(d.M), d.D, 12, 0, 0, 0, time.UTC) }

// IsZero tells whether the date was left empty.
func (d Date) IsZero() bool { return d == Date{} }

// String returns YYYY-MM-DD (the database and <input type="date"> format).
func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Y, d.M, d.D)
}

// BR returns DD/MM/AAAA.
func (d Date) BR() string { return fmt.Sprintf("%02d/%02d/%04d", d.D, d.M, d.Y) }

// BRShort returns DD/MM.
func (d Date) BRShort() string { return fmt.Sprintf("%02d/%02d", d.D, d.M) }

// AddDays adds n days.
func (d Date) AddDays(n int) Date { return fromTime(d.asTime().AddDate(0, 0, n)) }

// Before tells whether d comes before o.
func (d Date) Before(o Date) bool { return d.asTime().Before(o.asTime()) }

// DaysBetween returns b − a in days.
func DaysBetween(a, b Date) int { return int(b.asTime().Sub(a.asTime()).Hours() / 24) }

// Today is the current date in São Paulo.
func Today(now time.Time) Date { return fromTime(now.In(saoPauloTZ)) }

// SaoPauloTZ is the São Paulo time zone.
var SaoPauloTZ = saoPauloTZ
