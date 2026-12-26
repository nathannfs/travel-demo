package itinerary

import (
	"cmp"
	"slices"
	"strings"
)

// Participant of a trip. Family joins people who share a wallet: they settle as one.
type Participant struct {
	ID     string
	TripID string
	Name   string
	Family string
}

// Validate returns errors per form field.
func (p *Participant) Validate() map[string]string {
	e := map[string]string{}
	p.Name, p.Family = strings.TrimSpace(p.Name), strings.TrimSpace(p.Family)
	if p.Name == "" || !fits(p.Name, 60) {
		e["name"] = "Informe um nome de até 60 caracteres."
	}
	if !fits(p.Family, 60) {
		e["family"] = "Use até 60 caracteres."
	}
	return e
}

// splitCents divides equally and never loses a cent: the ones left over go one each to the first ids.
func splitCents(total int64, ids []string) map[string]int64 {
	out := make(map[string]int64, len(ids))
	n := int64(len(ids))
	for i, id := range ids {
		out[id] = total / n
		if int64(i) < total%n {
			out[id]++
		}
	}
	return out
}

// Balance of one participant in cents of reais. Net above zero receives, below zero pays.
type Balance struct {
	Participant Participant
	Paid        int64
	Share       int64
	Net         int64
}

// Debt is what is still to pay (0 when even or receiving).
func (b Balance) Debt() int64 { return max(-b.Net, 0) }

// Balances adds up what each person paid and what each one's part was.
func Balances(people []Participant, expenses []Expense) []Balance {
	out := make([]Balance, len(people))
	at := make(map[string]*Balance, len(people))
	for i, p := range people {
		out[i].Participant = p
		at[p.ID] = &out[i]
	}
	for _, x := range expenses {
		if b := at[x.PaidBy]; b != nil {
			b.Paid += x.AmountBRL
		}
		for id, v := range splitCents(x.AmountBRL, x.SharedWith) {
			if b := at[id]; b != nil {
				b.Share += v
			}
		}
	}
	for i := range out {
		out[i].Net = out[i].Paid - out[i].Share
	}
	return out
}

// Settlement is one payment that brings the trip closer to even.
type Settlement struct {
	From, To string
	Amount   int64
}

type wallet struct {
	name   string
	amount int64
}

// Settle answers who pays whom: the biggest debt meets the biggest credit until everybody is even.
// With n wallets it never takes more than n-1 payments. People of one family count as one wallet.
func Settle(balances []Balance) []Settlement {
	nets := map[string]int64{}
	for _, b := range balances {
		name := b.Participant.Name
		if b.Participant.Family != "" {
			name = "Família " + b.Participant.Family
		}
		nets[name] += b.Net
	}
	var owing, receiving []wallet
	for name, v := range nets {
		if v < 0 {
			owing = append(owing, wallet{name, -v})
		} else if v > 0 {
			receiving = append(receiving, wallet{name, v})
		}
	}
	biggest := func(a, b wallet) int {
		return cmp.Or(cmp.Compare(b.amount, a.amount), strings.Compare(a.name, b.name))
	}
	var out []Settlement
	for len(owing) > 0 && len(receiving) > 0 {
		slices.SortFunc(owing, biggest)
		slices.SortFunc(receiving, biggest)
		v := min(owing[0].amount, receiving[0].amount)
		out = append(out, Settlement{From: owing[0].name, To: receiving[0].name, Amount: v})
		if owing[0].amount -= v; owing[0].amount == 0 {
			owing = owing[1:]
		}
		if receiving[0].amount -= v; receiving[0].amount == 0 {
			receiving = receiving[1:]
		}
	}
	return out
}
