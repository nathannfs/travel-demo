package web

import (
	"net/http"
	"strings"

	"github.com/nathannfs/travel-hub/internal/br"
	"github.com/nathannfs/travel-hub/internal/db"
	"github.com/nathannfs/travel-hub/internal/itinerary"
	"github.com/nathannfs/travel-hub/internal/trip"
	"github.com/nathannfs/travel-hub/internal/web/ui"
)

// money reads everything the expenses and split tabs show.
func (q *request) money() (tripData, error) {
	t, err := q.trip()
	if err != nil {
		return tripData{}, err
	}
	d := tripData{Trip: t, Stage: t.Stage(br.Today(q.Now())), Names: map[string]string{}}
	if d.Expenses, err = q.Itinerary.Expenses(q.r.Context(), t.ID); err != nil {
		return d, err
	}
	people, err := q.Itinerary.Participants(q.r.Context(), t.ID)
	if err != nil {
		return d, err
	}
	for _, p := range people {
		d.Names[p.ID] = p.Name
	}
	d.Total, d.ByCurrency = itinerary.Totals(d.Expenses)
	d.Balances = itinerary.Balances(people, d.Expenses)
	d.Settlements = itinerary.Settle(d.Balances)
	for _, s := range d.Settlements {
		d.ToSettle += s.Amount
	}
	return d, nil
}

// Left is what remains of the budget; below zero the trip went over it.
func (d tripData) Left() int64 { return d.Trip.Budget - d.Total }

// Over is how much the trip went over the budget.
func (d tripData) Over() int64 { return d.Total - d.Trip.Budget }

func (q *request) expenses() error {
	d, err := q.money()
	if err != nil {
		return err
	}
	return q.draw(http.StatusOK, "expenses", inTrip(d.Trip, "Gastos", d))
}

func (q *request) expenseForm(t trip.Trip, x *itinerary.Expense, title, notice string) (form, error) {
	people, err := q.Itinerary.Participants(q.r.Context(), t.ID)
	if err != nil {
		return form{}, err
	}
	names := make([]ui.Option, len(people))
	for i, p := range people {
		names[i] = ui.Option{Value: p.ID, Label: p.Name}
	}
	fields := map[string]string{"day": x.Day.BR(), "description": x.Description, "category": x.Category, "currency": x.Currency,
		"amount": br.BRLField(x.Amount), "rate": x.RateBR(), "paid_by": x.PaidBy, "shared": strings.Join(x.SharedWith, ",")}
	return form{
		screen: "expense_form",
		page:   inTrip(t, title, nil),
		data: formData{Action: "/trips/" + t.ID + "/expenses", Back: "/trips/" + t.ID + "/expenses",
			Categories: options(itinerary.Categories, itinerary.CategoryLabel), Payers: names, Sharers: names},
		fields: fields,
		read: func(f *ui.Form) map[string]string {
			*x = itinerary.Expense{ID: x.ID, TripID: t.ID, Day: f.Date("day"), Description: f.Text("description"), Category: f.Text("category"),
				Currency: f.Text("currency"), Rate: f.Text("rate"), Amount: f.Money("amount"), PaidBy: f.Text("paid_by"), SharedWith: f.Multi("shared")}
			return x.Validate()
		},
		errors: map[error]map[string]string{db.ErrNotFound: {"paid_by": "Alguém dessa lista não está mais na viagem."}},
		notice: notice,
	}, nil
}

func (q *request) newExpenseForm() (form, error) {
	t, err := q.trip()
	if err != nil {
		return form{}, err
	}
	x := &itinerary.Expense{Day: br.Today(q.Now()), Category: "food", Currency: "EUR"}
	f, err := q.expenseForm(t, x, "Anotar gasto", "Gasto anotado")
	if err != nil {
		return form{}, err
	}
	f.data.IsNew = true
	everybody := make([]string, len(f.data.Sharers))
	for i, p := range f.data.Sharers {
		everybody[i] = p.Value
	}
	f.fields["shared"] = strings.Join(everybody, ",")
	f.store = func() error {
		_, err := q.Itinerary.CreateExpense(q.r.Context(), *x)
		return err
	}
	return f, nil
}

func (q *request) newExpense() error    { return q.with(q.newExpenseForm, q.show) }
func (q *request) createExpense() error { return q.with(q.newExpenseForm, q.save) }

func (q *request) expense() (trip.Trip, itinerary.Expense, error) {
	return entry(q, func(tripID, id string) (itinerary.Expense, error) {
		return q.Itinerary.Expense(q.r.Context(), tripID, id)
	})
}

func (q *request) editExpenseForm() (form, error) {
	t, x, err := q.expense()
	if err != nil {
		return form{}, err
	}
	f, err := q.expenseForm(t, &x, "Editar gasto", "Gasto salvo")
	if err != nil {
		return form{}, err
	}
	f.data.Action += "/" + x.ID
	f.store = func() error { return q.Itinerary.UpdateExpense(q.r.Context(), x) }
	return f, nil
}

func (q *request) editExpense() error   { return q.with(q.editExpenseForm, q.show) }
func (q *request) updateExpense() error { return q.with(q.editExpenseForm, q.save) }

func (q *request) confirmExpenseDelete() error {
	t, x, err := q.expense()
	if err != nil {
		return err
	}
	list := "/trips/" + t.ID + "/expenses"
	return q.confirm(inTrip(t, "Apagar", nil), ui.Confirmation{
		Title: "Apagar o gasto?", Text: "“" + x.Description + "” sai da conta e os saldos mudam. Não dá para desfazer.",
		Action: list + "/" + x.ID + "/delete", Back: list, Button: "Apagar gasto",
	})
}

func (q *request) deleteExpense() error {
	return q.remove("/expenses", "Gasto apagado", func(t trip.Trip, id string) error { return q.Itinerary.DeleteExpense(q.r.Context(), t.ID, id) })
}
