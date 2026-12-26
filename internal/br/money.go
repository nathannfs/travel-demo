package br

import (
	"errors"
	"strconv"
	"strings"
)

var errBRL = errors.New("valor inválido (ex.: 12.000 ou 12.000,50)")

// ParseBRL reads an amount typed the Brazilian way and returns cents.
// A dot separates thousands, a comma separates up to 2 decimals. No sign allowed.
func ParseBRL(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, errBRL
	}
	integer, decimal, hasComma := strings.Cut(s, ",")
	if strings.Contains(decimal, ",") || (hasComma && (len(decimal) == 0 || len(decimal) > 2)) {
		return 0, errBRL
	}
	if strings.Contains(integer, ".") {
		groups := strings.Split(integer, ".")
		if len(groups[0]) == 0 || len(groups[0]) > 3 {
			return 0, errBRL
		}
		for _, g := range groups[1:] {
			if len(g) != 3 {
				return 0, errBRL
			}
		}
		integer = strings.Join(groups, "")
	}
	if !digitsOnly(integer) || (hasComma && !digitsOnly(decimal)) {
		return 0, errBRL
	}
	brl, err := strconv.ParseInt(integer, 10, 64)
	if err != nil || brl > 1e12 {
		return 0, errBRL
	}
	var cent int64
	if hasComma {
		cent, _ = strconv.ParseInt(decimal, 10, 64)
		if len(decimal) == 1 {
			cent *= 10
		}
	}
	return brl*100 + cent, nil
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// FormatBRL writes cents as "R$ 1.234,56".
func FormatBRL(c int64) string {
	brl := strconv.FormatInt(c/100, 10)
	var b strings.Builder
	for i, r := range brl {
		if i > 0 && (len(brl)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	cent := c % 100
	return "R$ " + b.String() + "," + string(rune('0'+cent/10)) + string(rune('0'+cent%10))
}

// BRLField writes cents as a form field value ("12.000,50"; empty when 0).
func BRLField(c int64) string {
	if c == 0 {
		return ""
	}
	return strings.TrimPrefix(FormatBRL(c), "R$ ")
}
