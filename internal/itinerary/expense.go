package itinerary

import (
	"errors"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/nathannfs/travel-hub/internal/br"
)

// Categories of an expense.
var Categories = []string{"food", "transport", "tour", "shopping", "lodging", "other"}

// CategoryLabel is the name shown on screen.
func CategoryLabel(c string) string {
	return map[string]string{"food": "Comida", "transport": "Transporte", "tour": "Passeio", "shopping": "Compras", "lodging": "Hospedagem", "other": "Outro"}[c]
}

// Expense in the currency it was paid in, with the rate of that day.
type Expense struct {
	ID          string
	TripID      string
	Day         br.Date
	Description string
	Category    string
	Currency    string   // ISO 4217 (EUR, USD, BRL…)
	Amount      int64    // cents of the currency
	Rate        string   // reais for 1 unit of the currency, as "6.12"
	AmountBRL   int64    // cents in reais, set by Validate
	PaidBy      string   // participant id
	SharedWith  []string // participant ids, in equal parts
}

// RateBR shows the rate with a comma.
func (x Expense) RateBR() string { return strings.Replace(x.Rate, ".", ",", 1) }

const maxBRL = 1e11 // R$ 1 billion in cents: far above any trip, far below an int64 overflow

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	// big.Rat would also take "1/3" and "1e999999999", and computing the second one stops the server.
	decimalRate = regexp.MustCompile(`^\d{1,6}(\.\d{1,6})?$`)
	errRate     = errors.New("invalid rate")
)

// ToBRL multiplies exactly, with no floating point, and rounds half a cent up.
func ToBRL(amount int64, rate string) (int64, error) {
	if !decimalRate.MatchString(rate) {
		return 0, errRate
	}
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 {
		return 0, errRate
	}
	r.Mul(r, new(big.Rat).SetInt64(amount))
	r.Add(r, big.NewRat(1, 2))
	return new(big.Int).Quo(r.Num(), r.Denom()).Int64(), nil
}

// Validate returns errors per form field and fills AmountBRL.
func (x *Expense) Validate() map[string]string {
	e := map[string]string{}
	x.Description = strings.TrimSpace(x.Description)
	if x.Day.IsZero() {
		e["day"] = "Informe o dia."
	}
	if x.Description == "" || !fits(x.Description, 120) {
		e["description"] = "Descreva em até 120 caracteres."
	}
	if !slices.Contains(Categories, x.Category) {
		e["category"] = "Escolha uma categoria da lista."
	}
	x.Currency = strings.ToUpper(strings.TrimSpace(x.Currency))
	if !currencyCode.MatchString(x.Currency) {
		e["currency"] = "Use as 3 letras da moeda (EUR, USD…)."
	}
	x.Rate = strings.Replace(strings.TrimSpace(x.Rate), ",", ".", 1)
	if x.Currency == "BRL" {
		x.Rate = "1"
	}
	if x.Amount <= 0 || x.Amount > maxBRL {
		e["amount"] = "Informe um valor maior que zero."
	} else if v, err := ToBRL(x.Amount, x.Rate); err != nil {
		e["rate"] = "Use a cotação do dia (ex.: 6,12)."
	} else if v > maxBRL {
		e["amount"] = "Esse valor passa do limite."
	} else {
		x.AmountBRL = v
	}
	if x.PaidBy == "" {
		e["paid_by"] = "Diga quem pagou."
	}
	slices.Sort(x.SharedWith)
	x.SharedWith = slices.Compact(x.SharedWith)
	if len(x.SharedWith) == 0 {
		e["shared"] = "Escolha com quem dividir."
	}
	return e
}

// CurrencyTotal is how much was spent in one currency, in its cents.
type CurrencyTotal struct {
	Currency string
	Amount   int64
}

// Totals adds up the trip in reais and in each currency.
func Totals(expenses []Expense) (brl int64, byCurrency []CurrencyTotal) {
	sums := map[string]int64{}
	for _, x := range expenses {
		brl += x.AmountBRL
		sums[x.Currency] += x.Amount
	}
	for c, v := range sums {
		byCurrency = append(byCurrency, CurrencyTotal{c, v})
	}
	slices.SortFunc(byCurrency, func(a, b CurrencyTotal) int { return strings.Compare(a.Currency, b.Currency) })
	return brl, byCurrency
}
