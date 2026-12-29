// SPDX-License-Identifier: GPL-3.0-or-later

package suivi

import (
	"testing"

	"familycocon/internal/donnees"
)

// Kilomètres faits : compteur changé, fautes de frappe.
func TestParcourus(t *testing.T) {
	for nom, x := range map[string]struct {
		km   []int64
		veut int64
	}{
		"normal":                     {[]int64{10000, 10500, 11200}, 1200},
		"vide":                       {nil, 0},
		"compteur changé":            {[]int64{149000, 150000, 200, 900}, 1700},
		"changé, un seul relevé":     {[]int64{149000, 150000, 200}, 1000},
		"faute trop haute":           {[]int64{11000, 120000, 12000, 12500}, 1500},
		"faute trop basse":           {[]int64{11000, 1200, 12000, 12500}, 1500},
		"faute au premier":           {[]int64{850000, 85000, 86000}, 1000},
		"même kilométrage deux fois": {[]int64{11000, 11000, 12000}, 1000},
	} {
		var l []donnees.KmCarnetObjetRow
		for _, k := range x.km {
			l = append(l, donnees.KmCarnetObjetRow{Jour: "2026-01-01", Km: k})
		}
		var total int64
		for _, n := range parcourus(l) {
			total += n
		}
		if total != x.veut {
			t.Errorf("%s : %d, attendu %d", nom, total, x.veut)
		}
	}
}

// GPL et essence : deux réservoirs, pas de consommation inventée.
func TestDeuxReservoirs(t *testing.T) {
	l := []donnees.PleinsPeriodeObjetRow{{ID: 1, Jour: "2026-01-01", Km: 10000, Litres: 4000, Carburant: "GPL"},
		{ID: 2, Jour: "2026-01-10", Km: 10400, Litres: 3000, Carburant: "SP95"}, {ID: 3, Jour: "2026-01-11", Km: 10450, Litres: 2500, Carburant: "GPL"}}
	if c := consommations(l); len(c) != 0 {
		t.Errorf("GPL et essence : %+v", c)
	}
	for i := range l {
		l[i].Carburant = []string{"SP95", "E85", ""}[i]
	}
	if c := consommations(l); len(c) == 0 {
		t.Error("même réservoir : rien")
	}
}
