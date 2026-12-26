package demo

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
)

const (
	saoPaulo    = "America/Sao_Paulo"
	lisbon      = "Europe/Lisbon"
	madrid      = "Europe/Madrid"
	buenosAires = "America/Argentina/Buenos_Aires"
)

// A sample trip. Days count from its start, so it never looks old. Everybody and everything here is made up.
type sample struct {
	name         string
	destinations []string
	startsIn     int // days from today
	days         int
	budget       int64
	people       []itinerary.Participant
	items        []sampleItem
	expenses     []sampleExpense
}

type sampleItem struct {
	kind, title        string
	day                int
	hour, zone         string
	endDay             int
	endHour, endZone   string
	from, to, comments string
}

type sampleExpense struct {
	day            int
	what, category string
	currency, rate string
	amount         int64
	payer          int   // index in people
	sharers        []int // nil = everybody
}

var samples = []sample{
	{
		name: "Portugal e Espanha", destinations: []string{"Lisboa", "Porto", "Madri"}, startsIn: 45, days: 12, budget: 4_000_000,
		people: []itinerary.Participant{{Name: "Ana", Family: "Lima"}, {Name: "Davi", Family: "Lima"}, {Name: "Bruno"}, {Name: "Carla"}},
		items: []sampleItem{
			{"flight", "Voo São Paulo → Lisboa", 0, "22:20", saoPaulo, 1, "13:05", lisbon, "Aeroporto de Guarulhos", "Aeroporto de Lisboa", "Uma mala despachada por pessoa."},
			{"hotel", "Apartamento na Graça", 1, "15:00", lisbon, 6, "11:00", lisbon, "Graça, Lisboa", "", "A chave fica no cofre da entrada."},
			{"tour", "Sintra: Palácio da Pena e Quinta da Regaleira", 3, "09:30", lisbon, 3, "18:00", lisbon, "Estação do Rossio, Lisboa", "Palácio da Pena, Sintra", ""},
			{"bus", "Bate e volta no Porto", 4, "07:00", lisbon, 4, "22:30", lisbon, "Terminal do Oriente, Lisboa", "Porto", "Levar casaco."},
			{"flight", "Voo Lisboa → Madri", 6, "14:40", lisbon, 6, "17:15", madrid, "Aeroporto de Lisboa", "Aeroporto de Madri-Barajas", ""},
			{"hotel", "Hotel em Malasaña", 6, "18:00", madrid, 12, "11:00", madrid, "Malasaña, Madri", "", ""},
			{"tour", "Museu do Prado", 8, "10:00", madrid, 8, "13:00", madrid, "Museu do Prado, Madri", "", ""},
		},
		expenses: []sampleExpense{
			{0, "Passagens dos quatro", "transport", "BRL", "1", 1_712_000, 0, nil},
			{1, "Apartamento em Lisboa", "lodging", "EUR", "6.12", 118_000, 2, nil},
			{2, "Jantar no Time Out Market", "food", "EUR", "6.12", 9_640, 3, nil},
			{3, "Ingressos de Sintra", "tour", "EUR", "6.15", 6_200, 1, nil},
			{4, "Ônibus para o Porto", "transport", "EUR", "6.15", 5_600, 2, []int{0, 1, 2}},
			{5, "Azulejos e lembranças", "shopping", "EUR", "6.18", 4_750, 0, []int{0, 3}},
			{6, "Hotel em Madri", "lodging", "EUR", "6.18", 94_000, 3, nil},
			{8, "Museu do Prado", "tour", "EUR", "6.18", 6_000, 2, nil},
		},
	},
	{
		name: "Feriado em Buenos Aires", destinations: []string{"Buenos Aires"}, startsIn: -60, days: 4,
		people: []itinerary.Participant{{Name: "Ana"}, {Name: "Bruno"}, {Name: "Carla"}},
		items: []sampleItem{
			{"flight", "Voo São Paulo → Buenos Aires", 0, "08:10", saoPaulo, 0, "11:05", buenosAires, "Aeroporto de Guarulhos", "Aeroparque, Buenos Aires", ""},
			{"hotel", "Hotel em Palermo", 0, "14:00", buenosAires, 4, "10:00", buenosAires, "Palermo, Buenos Aires", "", ""},
			{"tour", "Feira de San Telmo", 2, "10:00", buenosAires, 2, "13:00", buenosAires, "San Telmo, Buenos Aires", "", ""},
		},
		expenses: []sampleExpense{
			{0, "Hotel em Palermo", "lodging", "USD", "5.40", 36_000, 1, nil},
			{1, "Jantar com tango", "food", "USD", "5.40", 13_500, 0, nil},
			{2, "Táxis", "transport", "BRL", "1", 18_000, 2, nil},
		},
	},
}

func seed(ctx context.Context, c *Copy, now time.Time) error {
	for _, s := range samples {
		if err := s.store(ctx, c, br.Today(now).AddDays(s.startsIn)); err != nil {
			return fmt.Errorf("sample %q: %w", s.name, err)
		}
	}
	return nil
}

func (s sample) store(ctx context.Context, c *Copy, start br.Date) error {
	tripID, err := c.Trips.Create(ctx, trip.Trip{Name: s.name, Destinations: s.destinations, StartsOn: start, EndsOn: start.AddDays(s.days), Budget: s.budget})
	if err != nil {
		return err
	}
	ids := make([]string, len(s.people))
	for i, p := range s.people {
		p.TripID = tripID
		if ids[i], err = c.Itinerary.CreateParticipant(ctx, p); err != nil {
			return err
		}
	}
	for _, i := range s.items {
		item := itinerary.Item{
			TripID: tripID, Kind: i.kind, Title: i.title, Location: i.from, Destination: i.to, Notes: i.comments,
			Start: start.AddDays(i.day).String() + "T" + i.hour, StartTZ: i.zone,
			End: start.AddDays(i.endDay).String() + "T" + i.endHour, EndTZ: i.endZone,
		}
		if problems := item.Validate(); len(problems) > 0 {
			return fmt.Errorf("item %q: %v", i.title, problems)
		}
		if _, err := c.Itinerary.CreateItem(ctx, item); err != nil {
			return err
		}
	}
	for _, e := range s.expenses {
		x := itinerary.Expense{
			TripID: tripID, Day: start.AddDays(e.day), Description: e.what, Category: e.category,
			Currency: e.currency, Rate: e.rate, Amount: e.amount, PaidBy: ids[e.payer],
		}
		for i, id := range ids {
			if e.sharers == nil || slices.Contains(e.sharers, i) {
				x.SharedWith = append(x.SharedWith, id)
			}
		}
		if problems := x.Validate(); len(problems) > 0 {
			return fmt.Errorf("expense %q: %v", e.what, problems)
		}
		if _, err := c.Itinerary.CreateExpense(ctx, x); err != nil {
			return err
		}
	}
	return nil
}
