package br

import "testing"

func TestParseBRL(t *testing.T) {
	good := map[string]int64{
		"1234": 123400, "1.234": 123400, "1.234,56": 123456, "R$ 1.234,5": 123450,
		" 12000 ": 1200000, "0": 0, "R$1.000.000,00": 100000000, "12,3": 1230,
	}
	for s, wants := range good {
		got, err := ParseBRL(s)
		if err != nil || got != wants {
			t.Errorf("%q = %d, %v; want %d", s, got, err, wants)
		}
	}
	for _, s := range []string{"abc", "12,3,4", "-5", "1,234", "", "1.23.4,00x", "R$"} {
		if _, err := ParseBRL(s); err == nil {
			t.Errorf("%q should fail", s)
		}
	}
}

func TestFormatBRL(t *testing.T) {
	cases := map[int64]string{123456: "R$ 1.234,56", 0: "R$ 0,00", 100000000: "R$ 1.000.000,00", 5: "R$ 0,05"}
	for c, wants := range cases {
		if got := FormatBRL(c); got != wants {
			t.Errorf("%d = %q; want %q", c, got, wants)
		}
	}
}
