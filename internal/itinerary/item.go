// Package itinerary is what happens on a trip: the timeline, the expenses and who owes whom.
package itinerary

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ItemKinds are the kinds of timeline item.
var ItemKinds = []string{"flight", "hotel", "bus", "tour", "other"}

// KindLabel is the name shown on screen.
func KindLabel(k string) string {
	return map[string]string{"flight": "Voo", "hotel": "Hotel", "bus": "Ônibus", "tour": "Passeio", "other": "Outro"}[k]
}

// zones maps the time zones the form offers to the city people know them by.
// Only these are accepted: a zone name becomes a file lookup inside the time package.
var zones = map[string]string{
	"America/Sao_Paulo": "São Paulo", "America/Argentina/Buenos_Aires": "Buenos Aires", "America/Santiago": "Santiago",
	"America/New_York": "Nova York", "Europe/Lisbon": "Lisboa", "Europe/Madrid": "Madri", "Europe/Paris": "Paris",
	"Europe/Rome": "Roma", "Europe/London": "Londres", "Europe/Amsterdam": "Amsterdã", "Europe/Berlin": "Berlim", "Asia/Tokyo": "Tóquio",
}

// Zones lists the accepted time zones by city name.
func Zones() []string {
	out := make([]string, 0, len(zones))
	for z := range zones {
		out = append(out, z)
	}
	slices.SortFunc(out, func(a, b string) int { return strings.Compare(zones[a], zones[b]) })
	return out
}

// ZoneLabel is the city of a time zone.
func ZoneLabel(z string) string { return zones[z] }

const localFormat = "2006-01-02T15:04"

// Item of the timeline. Times are local ("2006-01-02T15:04"), each end in its own time zone:
// a ticket says 22:40 in São Paulo and 12:15 in Lisbon, and that is what people read.
type Item struct {
	ID          string
	TripID      string
	Kind        string
	Title       string
	Start       string
	StartTZ     string
	End         string
	EndTZ       string
	Location    string // where it starts or is
	Destination string // where it goes
	Link        string
	Notes       string
}

func instant(local, zone string) (time.Time, bool) {
	if zones[zone] == "" {
		return time.Time{}, false
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(localFormat, local, loc)
	return t, err == nil
}

// Moment is the start as an instant, to sort items of different time zones.
func (it Item) Moment() time.Time {
	t, _ := instant(it.Start, it.StartTZ)
	return t
}

// Duration is the real time between the two ends (0 without an end).
func (it Item) Duration() time.Duration {
	start, ok1 := instant(it.Start, it.StartTZ)
	end, ok2 := instant(it.End, it.EndTZ)
	if !ok1 || !ok2 {
		return 0
	}
	return end.Sub(start)
}

// RouteLink opens Google Maps with the way from Location to Destination by public transport.
func (it Item) RouteLink() string {
	if it.Location == "" || it.Destination == "" {
		return ""
	}
	q := url.Values{"api": {"1"}, "origin": {it.Location}, "destination": {it.Destination}, "travelmode": {"transit"}}
	return "https://www.google.com/maps/dir/?" + q.Encode()
}

func fits(s string, limit int) bool { return utf8.RuneCountInString(s) <= limit }

// Validate returns errors per form field.
func (it *Item) Validate() map[string]string {
	e := map[string]string{}
	it.Title = strings.TrimSpace(it.Title)
	if !slices.Contains(ItemKinds, it.Kind) {
		e["kind"] = "Escolha um tipo da lista."
	}
	if it.Title == "" || !fits(it.Title, 120) {
		e["title"] = "Dê um título de até 120 caracteres."
	}
	if zones[it.StartTZ] == "" {
		e["start_tz"] = "Escolha uma cidade da lista."
	} else if _, ok := instant(it.Start, it.StartTZ); !ok {
		e["start_day"] = "Informe dia e hora."
	}
	if it.End == "" {
		it.EndTZ = ""
	} else if zones[it.EndTZ] == "" {
		e["end_tz"] = "Escolha uma cidade da lista."
	} else if _, ok := instant(it.End, it.EndTZ); !ok {
		e["end_day"] = "Informe dia e hora."
	} else if len(e) == 0 && it.Duration() < 0 {
		e["end_day"] = "O fim vem antes do início, contando o fuso."
	}
	if it.Link != "" {
		if u, err := url.Parse(it.Link); err != nil || u.Scheme != "https" || u.Host == "" || !fits(it.Link, 500) {
			e["link"] = "Use um link completo, com https://."
		}
	}
	if !fits(it.Location, 200) {
		e["location"] = "Use até 200 caracteres."
	}
	if !fits(it.Destination, 200) {
		e["destination"] = "Use até 200 caracteres."
	}
	if !fits(it.Notes, 1000) {
		e["notes"] = "Use até 1.000 caracteres."
	}
	return e
}
