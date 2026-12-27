// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"testing"
	"time"
)

// Le premier du mois se dit « 1er », pas « 1 ».
func TestPremierDuMois(t *testing.T) {
	d := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, x := range [][2]string{
		{DateLongue(d), "Mardi 1er décembre"}, {TitreJour(d), "Mardi 1er"}, {DateLongue(d.AddDate(0, 0, 1)), "Mercredi 2 décembre"},
		{Periode("2026-12-01", "2026-12-05", d), "Du 1er au 5 décembre"}, {Periode("2026-11-28", "2026-12-01", d), "Du 28 novembre au 1er décembre"},
	} {
		if x[0] != x[1] {
			t.Errorf("%q, attendu %q", x[0], x[1])
		}
	}
}
