package web

import (
	"net/http"
	"strings"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

type tripRow struct {
	trip.Trip
	Stage string
	Total int64
}

func (q *request) trips() error {
	trips, err := q.Trips.List(q.r.Context())
	if err != nil {
		return err
	}
	today := br.Today(q.Now())
	rows := make([]tripRow, len(trips))
	for i, t := range trips {
		expenses, err := q.Itinerary.Expenses(q.r.Context(), t.ID)
		if err != nil {
			return err
		}
		total, _ := itinerary.Totals(expenses)
		rows[i] = tripRow{Trip: t, Stage: t.Stage(today), Total: total}
	}
	return q.draw(http.StatusOK, "trips", page{
		Title: "Viagens", Subtitle: "Roteiro, gastos e quem deve para quem", Active: "/trips", Breadcrumb: []crumb{{Label: "Viagens"}}, Data: rows,
	})
}

func (q *request) tripForm(t *trip.Trip, title, notice string) form {
	return form{
		screen: "trip_form",
		page:   page{Active: "/trips", Subtitle: "Destinos, datas e teto", Breadcrumb: []crumb{{"Viagens", "/trips"}, {Label: title}}},
		fields: map[string]string{},
		read: func(f *ui.Form) map[string]string {
			t.Name, t.Destinations, t.Budget = f.Text("name"), f.List("destinations"), f.Money("budget")
			t.StartsOn, t.EndsOn = f.Date("starts_on"), f.Date("ends_on")
			return t.Validate()
		},
		notice: notice,
	}
}

func (q *request) newTripForm() form {
	t := &trip.Trip{}
	f := q.tripForm(t, "Nova viagem", "Viagem criada")
	f.data = formData{Action: "/trips", Back: "/trips", IsNew: true}
	f.store = func() error {
		_, err := q.Trips.Create(q.r.Context(), *t)
		return err
	}
	return f
}

func (q *request) newTrip() error    { return q.show(q.newTripForm()) }
func (q *request) createTrip() error { return q.save(q.newTripForm()) }

func (q *request) editTripForm() (form, error) {
	t, err := q.trip()
	if err != nil {
		return form{}, err
	}
	f := q.tripForm(&t, "Editar viagem", "Viagem salva")
	f.data = formData{Action: "/trips/" + t.ID, Back: "/trips/" + t.ID}
	f.fields = map[string]string{"name": t.Name, "destinations": strings.Join(t.Destinations, ", "),
		"starts_on": t.StartsOn.BR(), "ends_on": t.EndsOn.BR(), "budget": br.BRLField(t.Budget)}
	f.store = func() error { return q.Trips.Update(q.r.Context(), t) }
	return f, nil
}

func (q *request) editTrip() error   { return q.with(q.editTripForm, q.show) }
func (q *request) updateTrip() error { return q.with(q.editTripForm, q.save) }

// with builds a form that may not exist (the trip or the entry was deleted) and shows or saves it.
func (q *request) with(build func() (form, error), do func(form) error) error {
	f, err := build()
	if err != nil {
		return err
	}
	return do(f)
}

func (q *request) confirmTripDelete() error {
	t, err := q.trip()
	if err != nil {
		return err
	}
	return q.confirm(inTrip(t, "Apagar", nil), ui.Confirmation{
		Title: "Apagar a viagem “" + t.Name + "”?", Text: "O roteiro, os gastos e as pessoas dela somem junto. Não dá para desfazer.",
		Action: "/trips/" + t.ID + "/delete", Back: "/trips/" + t.ID, Button: "Apagar viagem",
	})
}

func (q *request) deleteTrip() error {
	t, err := q.trip()
	if err != nil {
		return err
	}
	if err := q.Trips.Delete(q.r.Context(), t.ID); err != nil {
		return err
	}
	ui.Notify(q.w, "Viagem apagada", q.Secure)
	ui.Redirect(q.w, q.r, "/trips")
	return nil
}
