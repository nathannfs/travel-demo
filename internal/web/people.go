package web

import (
	"net/http"

	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

func (q *request) split() error {
	d, err := q.money()
	if err != nil {
		return err
	}
	return q.draw(http.StatusOK, "split", inTrip(d.Trip, "Divisão", d))
}

func (q *request) personForm(t trip.Trip, p *itinerary.Participant, title, notice string) form {
	return form{
		screen: "participant_form",
		page:   inTrip(t, title, nil),
		data:   formData{Action: "/trips/" + t.ID + "/people", Back: "/trips/" + t.ID + "/split"},
		fields: map[string]string{"name": p.Name, "family": p.Family},
		read: func(f *ui.Form) map[string]string {
			*p = itinerary.Participant{ID: p.ID, TripID: t.ID, Name: f.Text("name"), Family: f.Text("family")}
			return p.Validate()
		},
		errors: map[error]map[string]string{db.ErrDuplicate: {"name": "Já tem alguém com esse nome na viagem."}},
		notice: notice,
	}
}

func (q *request) newPersonForm() (form, error) {
	t, err := q.trip()
	if err != nil {
		return form{}, err
	}
	p := &itinerary.Participant{}
	f := q.personForm(t, p, "Adicionar pessoa", "Pessoa adicionada")
	f.data.IsNew = true
	f.store = func() error {
		_, err := q.Itinerary.CreateParticipant(q.r.Context(), *p)
		return err
	}
	return f, nil
}

func (q *request) newPerson() error    { return q.with(q.newPersonForm, q.show) }
func (q *request) createPerson() error { return q.with(q.newPersonForm, q.save) }

func (q *request) person() (trip.Trip, itinerary.Participant, error) {
	return entry(q, func(tripID, id string) (itinerary.Participant, error) {
		return q.Itinerary.Participant(q.r.Context(), tripID, id)
	})
}

func (q *request) editPersonForm() (form, error) {
	t, p, err := q.person()
	if err != nil {
		return form{}, err
	}
	f := q.personForm(t, &p, "Editar pessoa", "Pessoa salva")
	f.data.Action += "/" + p.ID
	f.store = func() error { return q.Itinerary.UpdateParticipant(q.r.Context(), p) }
	return f, nil
}

func (q *request) editPerson() error   { return q.with(q.editPersonForm, q.show) }
func (q *request) updatePerson() error { return q.with(q.editPersonForm, q.save) }

func (q *request) confirmPersonDelete() error {
	t, p, err := q.person()
	if err != nil {
		return err
	}
	return q.confirm(inTrip(t, "Tirar", nil), ui.Confirmation{
		Title: "Tirar " + p.Name + " da viagem?", Text: "Só dá para tirar quem não pagou nem divide nenhum gasto.",
		Action: "/trips/" + t.ID + "/people/" + p.ID + "/delete", Back: "/trips/" + t.ID + "/split", Button: "Tirar da viagem",
	})
}

func (q *request) deletePerson() error {
	return q.remove("/split", "Pessoa tirada da viagem", func(t trip.Trip, id string) error {
		return q.Itinerary.DeleteParticipant(q.r.Context(), t.ID, id)
	})
}
