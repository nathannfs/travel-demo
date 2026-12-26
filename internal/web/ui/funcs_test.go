package ui

import "testing"

func TestThousands(t *testing.T) {
	for n, wants := range map[int]string{0: "0", 999: "999", 7760: "7.760", 1234567: "1.234.567", -1200: "-1.200"} {
		if got := thousands(n); got != wants {
			t.Errorf("thousands(%d) = %q; want %q", n, got, wants)
		}
	}
}
