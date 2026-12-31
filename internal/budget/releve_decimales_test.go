// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import "testing"

// Un relevé avec 4 décimales : « -12.5000 » fait 12,50 €, pas 125 000 €.
func TestMontantReleveDecimales(t *testing.T) {
	for s, attendu := range map[string]int64{
		"-12.5000": -1250, "12,5000": 1250, "1.234,5678": 123457, "1234.5649": 123456, "0,005": 1, "0.004": 0, "-0,9999": -100,
		"1.234": 123400, "1,234,567": 123456700, "1.234,56": 123456, // inchangés
	} {
		if c, ok := montantReleve(s); !ok || c != attendu {
			t.Errorf("%s : %d (%v), attendu %d", s, c, ok, attendu)
		}
	}
	if c, ok := montantReleve("12.34ab"); ok {
		t.Errorf("« 12.34ab » pris pour %d", c)
	}
}
