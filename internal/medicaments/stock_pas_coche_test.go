// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"context"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Le stock est suivi, mais personne ne coche : la date de fin ne recule pas,
// « Racheter » part un seul matin (il partait tous les matins).
func TestRacheterSansCocher(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/medicaments/nouveau")
	if code, p := marie.Post("/medicaments", map[string]string{"nom": "Vitamine D", "membre": "1", "heure": "08:00", "tous_les": "1", "du": cle(-60), "stock": "5"}); code != 200 {
		t.Fatal(code, p)
	}
	m := &Module{a: a}
	f, err := a.Q.FamilleParID(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	// Matin par matin : au lieu d'avancer l'horloge, le jour du compte recule.
	matins := 0
	for j := range 7 {
		if _, err := a.DB.Exec("UPDATE medicaments SET stock_le = ?", cle(-j)); err != nil {
			t.Fatal(err)
		}
		debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
		l, err := m.echeances(context.Background(), f, debut, debut.AddDate(0, 0, 1))
		if err != nil {
			t.Fatal(err)
		}
		matins += len(l)
	}
	if matins != 1 {
		t.Errorf("« Racheter » envoyé %d matins, attendu 1", matins)
	}
	// Six jours après, la boîte est finie : la page le dit.
	if _, p := marie.Get("/medicaments"); !strings.Contains(p, "à recompter") {
		t.Error("la page ne demande pas de recompter")
	}
	// Une prise cochée compte de nouveau à partir d'aujourd'hui.
	marie.Post("/medicaments/1/prise", map[string]string{"heure": "08:00", "fait": "1"})
	compte(t, a, cle(0), 4)
}

// Modifier la note ne recompte pas le stock ; « Recompté aujourd'hui », si.
func TestStockRecompte(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	hier := auj.AddDate(0, 0, -3).Format(formatJour)
	marie.Get("/medicaments/nouveau")
	marie.Post("/medicaments", map[string]string{"nom": "Vitamine D", "membre": "1", "heure": "08:00", "tous_les": "1", "du": hier, "stock": "30"})
	if _, err := a.DB.Exec("UPDATE medicaments SET stock_le = ?", hier); err != nil {
		t.Fatal(err)
	}
	_, page := marie.Get("/medicaments/1")
	v := essai.Formulaire(t, page, "/medicaments/1")
	v.Set("note", "Pendant le repas")
	marie.PostValeurs("/medicaments/1", v)
	compte(t, a, hier, 30)
	v.Set("stock_verifie", "1")
	marie.PostValeurs("/medicaments/1", v)
	compte(t, a, auj.Format(formatJour), 30)
}

// compte : le stock et le jour où il a été compté.
func compte(t *testing.T, a *appli.App, jour string, stock int) {
	t.Helper()
	var le string
	var n int
	if err := a.DB.QueryRow("SELECT stock_le, stock FROM medicaments").Scan(&le, &n); err != nil || le != jour || n != stock {
		t.Errorf("compté le %s : %d (%v), attendu le %s : %d", le, n, err, jour, stock)
	}
}

func TestFinPrevue(t *testing.T) {
	x := donnees.Medicament{ID: 1, Heures: "08:00,20:00", TousLes: 1, Du: "2026-12-01", Stock: 5, StockLe: "2026-12-18"}
	faites := []donnees.MedicamentPrise{{MedicamentID: 1, Jour: "2026-12-18", Heure: "08:00"}}
	for _, jour := range []int{18, 19, 20, 25} { // la même fin, quel que soit le jour
		j, ok := finPrevue(x, time.Date(2026, 12, jour, 9, 0, 0, 0, time.UTC), faites)
		if !ok || j.Format(formatJour) != "2026-12-20" {
			t.Errorf("le %d : %v %v", jour, j, ok)
		}
	}
}
