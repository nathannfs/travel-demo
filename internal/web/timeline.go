package web

import (
	"net/http"
	"regexp"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

// tripData feeds the three tabs of a trip; each one fills what it shows.
type tripData struct {
	Trip  trip.Trip
	Stage string

	Items []itinerary.Item

	Expenses   []itinerary.Expense
	Names      map[string]string // participant id → name
	Total      int64
	ByCurrency []itinerary.CurrencyTotal

	Balances    []itinerary.Balance
	Settlements []itinerary.Settlement
	ToSettle    int64
}

func (q *request) timeline() error {
	t, err := q.trip()
	if err != nil {
		return err
	}
	items, err := q.Itinerary.Items(q.r.Context(), t.ID)
	if err != nil {
		return err
	}
	return q.draw(http.StatusOK, "timeline", inTrip(t, "Roteiro", tripData{Trip: t, Stage: t.Stage(br.Today(q.Now())), Items: items}))
}

var clock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// joinLocal turns a day and an hour of the form into "2006-01-02T15:04".
// Both empty → ""; anything incomplete → "?", which Validate refuses.
func joinLocal(day, hour string) string {
	if day == "" && hour == "" {
		return ""
	}
	d, err := br.ParseDateInput(day)
	if err != nil || !clock.MatchString(hour) {
		return "?"
	}
	return d.String() + "T" + hour
}

// splitLocal is the way back, for the edit form.
func splitLocal(s string) (day, hour string) {
	if len(s) != len("2006-01-02T15:04") {
		return "", ""
	}
	d, err := br.ParseDate(s[:10])
	if err != nil {
		return "", ""
	}
	return d.BR(), s[11:]
}

func (q *request) itemForm(t trip.Trip, it *itinerary.Item, title, notice string) form {
	startDay, startHour := splitLocal(it.Start)
	endDay, endHour := splitLocal(it.End)
	endTZ := it.EndTZ
	if endTZ == "" {
		endTZ = it.StartTZ
	}
	return form{
		screen: "item_form",
		page:   inTrip(t, title, nil),
		data: formData{Action: "/trips/" + t.ID + "/items", Back: "/trips/" + t.ID,
			Kinds: options(itinerary.ItemKinds, itinerary.KindLabel), Zones: options(itinerary.Zones(), itinerary.ZoneLabel)},
		fields: map[string]string{"kind": it.Kind, "title": it.Title, "start_day": startDay, "start_hour": startHour, "start_tz": it.StartTZ,
			"end_day": endDay, "end_hour": endHour, "end_tz": endTZ, "location": it.Location, "destination": it.Destination, "link": it.Link, "notes": it.Notes},
		read: func(f *ui.Form) map[string]string {
			*it = itinerary.Item{ID: it.ID, TripID: t.ID, Kind: f.Text("kind"), Title: f.Text("title"),
				Start: joinLocal(f.Text("start_day"), f.Text("start_hour")), StartTZ: f.Text("start_tz"),
				End: joinLocal(f.Text("end_day"), f.Text("end_hour")), EndTZ: f.Text("end_tz"),
				Location: f.Text("location"), Destination: f.Text("destination"), Link: f.Text("link"), Notes: f.Text("notes")}
			return it.Validate()
		},
		notice: notice,
	}
}

func (q *request) newItemForm() (form, error) {
	t, err := q.trip()
	if err != nil {
		return form{}, err
	}
	it := &itinerary.Item{Kind: "flight", StartTZ: "America/Sao_Paulo"}
	f := q.itemForm(t, it, "Incluir no roteiro", "Incluído no roteiro")
	f.data.IsNew = true
	f.fields["start_day"] = t.StartsOn.BR()
	f.store = func() error {
		_, err := q.Itinerary.CreateItem(q.r.Context(), *it)
		return err
	}
	return f, nil
}

func (q *request) newItem() error    { return q.with(q.newItemForm, q.show) }
func (q *request) createItem() error { return q.with(q.newItemForm, q.save) }

func (q *request) item() (trip.Trip, itinerary.Item, error) {
	return entry(q, func(tripID, id string) (itinerary.Item, error) { return q.Itinerary.Item(q.r.Context(), tripID, id) })
}

func (q *request) editItemForm() (form, error) {
	t, it, err := q.item()
	if err != nil {
		return form{}, err
	}
	f := q.itemForm(t, &it, "Editar item", "Item salvo")
	f.data.Action += "/" + it.ID
	f.store = func() error { return q.Itinerary.UpdateItem(q.r.Context(), it) }
	return f, nil
}

func (q *request) editItem() error   { return q.with(q.editItemForm, q.show) }
func (q *request) updateItem() error { return q.with(q.editItemForm, q.save) }

func (q *request) confirmItemDelete() error {
	t, it, err := q.item()
	if err != nil {
		return err
	}
	return q.confirm(inTrip(t, "Apagar", nil), ui.Confirmation{
		Title: "Apagar do roteiro?", Text: "“" + it.Title + "” some da linha do tempo. Não dá para desfazer.",
		Action: "/trips/" + t.ID + "/items/" + it.ID + "/delete", Back: "/trips/" + t.ID, Button: "Apagar item",
	})
}

func (q *request) deleteItem() error {
	return q.remove("", "Item apagado", func(t trip.Trip, id string) error { return q.Itinerary.DeleteItem(q.r.Context(), t.ID, id) })
}
