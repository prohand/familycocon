// SPDX-License-Identifier: GPL-3.0-or-later

package suivi

import (
	"math"
	"slices"
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Périodes des chiffres : 3, 6, 12 mois, une année, tout, des dates.
func TestPeriode(t *testing.T) {
	auj := time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC)
	f := func(d time.Time) string { return d.Format("2006-01-02") }
	for _, c := range []struct {
		cle, du, au, premier string
		debut, fin, cleOK    string
	}{
		{"", "", "", "", "2025-12-01", "2026-11-23", ""},
		{"3m", "", "", "", "2026-09-01", "2026-11-23", "3m"},
		{"6m", "", "", "", "2026-06-01", "2026-11-23", "6m"},
		{"2025", "", "", "", "2025-01-01", "2025-12-31", "2025"},
		{"2026", "", "", "", "2026-01-01", "2026-11-23", "2026"},
		{"2030", "", "", "", "2025-12-01", "2026-11-23", ""}, // année future : 12 mois
		{"tout", "", "", "2019-05-10", "2019-05-01", "2026-11-23", "tout"},
		{"dates", "2025-06-30", "2025-03-01", "", "2025-03-01", "2025-06-30", "dates"}, // dans le désordre
		{"dates", "2026-10-01", "2027-01-01", "", "2026-10-01", "2026-11-23", "dates"}, // pas après aujourd'hui
		{"dates", "n'importe", "quoi", "", "2025-12-01", "2026-11-23", ""},
		{"<script>", "", "", "", "2025-12-01", "2026-11-23", ""},
	} {
		d, fi, cle, titre := periode(c.cle, c.du, c.au, auj, c.premier)
		if f(d) != c.debut || f(fi) != c.fin || cle != c.cleOK || titre == "" {
			t.Errorf("%q %q %q : %s → %s (%q, %q)", c.cle, c.du, c.au, f(d), f(fi), cle, titre)
		}
	}
	// La période d'avant.
	d, fi, _, _ := periode("2026", "", "", auj, "")
	if a, b, nom, ok := avant("2026", d, fi); !ok || f(a) != "2025-01-01" || f(b) != "2025-11-23" || nom != "2025 (même période)" {
		t.Errorf("avant 2026 : %s %s %q", f(a), f(b), nom)
	}
	d, fi, _, _ = periode("3m", "", "", auj, "")
	if a, b, _, ok := avant("3m", d, fi); !ok || f(a) != "2026-06-01" || f(b) != "2026-08-23" {
		t.Errorf("avant 3 mois : %s %s", f(a), f(b))
	}
	if _, _, _, ok := avant("tout", d, fi); ok {
		t.Error("rien avant « tout »")
	}
	if ecart(96, 100) != "−4 %" || ecart(112, 100) != "+12 %" || ecart(1, 0) != "" {
		t.Error("écart en pourcentage")
	}
}

// Consommation de chaque plein complet ; un partiel compte au suivant.
func TestConsommations(t *testing.T) {
	l := consommations([]donnees.PleinsPeriodeObjetRow{
		{ID: 1, Jour: "2026-01-01", Libelle: "Plein", Km: 1000, Litres: 4000},
		{ID: 2, Jour: "2026-01-10", Libelle: "Plein partiel", Km: 1300, Litres: 1000},
		{ID: 3, Jour: "2026-01-20", Libelle: "Plein", Km: 1800, Litres: 3000},
		{ID: 4, Jour: "2026-01-30", Libelle: "Plein", Km: 2300, Litres: 2000},
	})
	if len(l) != 2 || l[0].id != 3 || virgule(l[0].l100, 1) != "5,0" || l[1].id != 4 || virgule(l[1].l100, 1) != "4,0" {
		t.Fatalf("%+v", l)
	}
	if s := stationsFrequentes([]string{"Total", "Leclerc", "Total", "une très longue remarque sur ce plein-là, pas une station", "Auchan"}, 2); len(s) != 2 || s[0] != "Total" || s[1] != "Leclerc" {
		t.Errorf("stations : %v", s)
	}
}

// Un plein noté sans kilométrage (ou un partiel avec un km trop bas) : ses
// litres comptent pour le plein complet suivant (avant : 4 L/100 au lieu de 8).
func TestConsommationsSansKm(t *testing.T) {
	l := consommations([]donnees.PleinsPeriodeObjetRow{
		{ID: 1, Jour: "2026-01-01", Libelle: "Plein", Km: 10000, Litres: 4000},
		{ID: 2, Jour: "2026-01-10", Libelle: "Plein", Km: 0, Litres: 4000},
		{ID: 3, Jour: "2026-01-20", Libelle: "Plein", Km: 11000, Litres: 4000},
		{ID: 4, Jour: "2026-01-25", Libelle: "Plein partiel", Km: 10500, Litres: 2000},
		{ID: 5, Jour: "2026-01-30", Libelle: "Plein", Km: 11500, Litres: 2000},
	})
	if len(l) != 2 || l[0].id != 3 || virgule(l[0].l100, 1) != "8,0" || l[1].id != 5 || virgule(l[1].l100, 1) != "8,0" {
		t.Fatalf("%+v", l)
	}
}

// Consommation d'ensemble (fiche du véhicule et onglet Chiffres) : pleins
// complets seulement, un plein partiel en dernier ne compte pas encore.
// L'ancien calcul de la fiche (tous les litres sauf le premier plein, sur
// toute la distance) donnait 66 L sur 900 km = 7,3.
func TestConsoTotale(t *testing.T) {
	l := consommations([]donnees.PleinsPeriodeObjetRow{
		{ID: 1, Jour: "2026-01-01", Libelle: "Plein", Km: 1000, Litres: 4000},
		{ID: 2, Jour: "2026-01-10", Libelle: "Plein", Km: 1600, Litres: 3600},
		{ID: 3, Jour: "2026-01-20", Libelle: "Plein partiel", Km: 1900, Litres: 3000},
	})
	if c := consoTotale(l); c != "6,0 L / 100 km" {
		t.Fatalf("%q", c)
	}
	if c := consoTotale(nil); c != "" {
		t.Fatalf("sans plein complet : %q", c)
	}
}

// Plein oublié : le plein d'après repart de zéro ; s'il est partiel, il faut
// attendre deux pleins complets pour calculer de nouveau.
func TestConsommationsPleinOublie(t *testing.T) {
	p := func(id, km, litres, oublie int64, libelle string) donnees.PleinsPeriodeObjetRow {
		return donnees.PleinsPeriodeObjetRow{ID: id, Km: km, Litres: litres, Oublie: oublie, Libelle: libelle}
	}
	l := consommations([]donnees.PleinsPeriodeObjetRow{
		p(1, 1000, 4000, 0, "Plein"), p(2, 1500, 3000, 0, "Plein"),
		p(3, 2500, 3000, 1, "Plein"), p(4, 3000, 3500, 0, "Plein"),
		p(5, 4000, 1000, 1, "Plein partiel"), p(6, 4200, 3000, 0, "Plein"), p(7, 4700, 4000, 0, "Plein"),
	})
	var ids []int64
	for _, x := range l {
		ids = append(ids, x.id)
	}
	if !slices.Equal(ids, []int64{2, 4, 7}) || math.Round(l[1].l100) != 7 || math.Round(l[2].l100) != 8 {
		t.Errorf("consommations : %+v", l)
	}
}
