package web

import (
	"errors"
	"maps"
	"net/http"

	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

// formData is what a form screen needs. The option lists are only filled where they are used.
type formData struct {
	ui.FormScreen
	Title, Action, Back string
	IsNew, InModal      bool

	Kinds, Zones, Categories, Payers, Sharers []ui.Option
}

// form is one form of the app: how to draw it, how to read it and how to store it.
type form struct {
	screen string
	page   page
	data   formData
	fields map[string]string                  // what it shows before anybody types
	read   func(f *ui.Form) map[string]string // reads and validates, returning errors per field
	store  func() error                       // runs only without errors
	errors map[error]map[string]string        // what a refusal of the database means on this form
	notice string
}

func (q *request) drawForm(f form, status int, fields, errs map[string]string) error {
	f.data.Title, f.data.InModal = f.page.Breadcrumb[len(f.page.Breadcrumb)-1].Label, ui.InModal(q.r)
	f.data.FormScreen = ui.FormScreen{Fields: fields, Errors: errs}
	f.page.Title, f.page.Data = f.data.Title, f.data
	return q.draw(status, f.screen, f.page)
}

func (q *request) show(f form) error { return q.drawForm(f, http.StatusOK, f.fields, nil) }

// save stores the form and goes back, or draws it again with what was typed and the errors.
func (q *request) save(f form) error {
	in, ok := ui.ReadForm(q.w, q.r)
	if !ok {
		return nil
	}
	errs := ui.MergeErrors(in.Errors, f.read(in))
	if len(errs) == 0 {
		err := f.store()
		if err == nil {
			ui.Notify(q.w, f.notice, q.Secure)
			ui.Redirect(q.w, q.r, f.data.Back)
			return nil
		}
		if errors.Is(err, db.ErrFull) {
			errs["form"] = "A demonstração tem um limite de registros. Apague algum antes de incluir outro."
		}
		for target, messages := range f.errors {
			if errors.Is(err, target) {
				maps.Copy(errs, messages)
			}
		}
		if len(errs) == 0 {
			return err
		}
	}
	return q.drawForm(f, http.StatusUnprocessableEntity, in.Values(), errs)
}

func (q *request) confirm(p page, c ui.Confirmation) error {
	p.Title, p.Data = c.Title, c
	return q.draw(http.StatusOK, "confirm", p)
}

// remove deletes one thing of the trip and goes back to its list.
func (q *request) remove(list, notice string, del func(t trip.Trip, id string) error) error {
	t, err := q.trip()
	if err != nil {
		return err
	}
	id, err := q.id("entry")
	if err != nil {
		return err
	}
	switch err := del(t, id); {
	case errors.Is(err, db.ErrInUse):
		notice = "Essa pessoa pagou ou divide algum gasto. Tire ela dos gastos antes."
	case err != nil:
		return err
	}
	ui.Notify(q.w, notice, q.Secure)
	ui.Redirect(q.w, q.r, "/trips/"+t.ID+list)
	return nil
}

// options builds a choice list out of values and the function that names them.
func options(values []string, label func(string) string) []ui.Option {
	out := make([]ui.Option, len(values))
	for i, v := range values {
		out[i] = ui.Option{Value: v, Label: label(v)}
	}
	return out
}
