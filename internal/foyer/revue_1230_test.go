// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// Montant corrigé dans Budget, puis une note ajoutée au carnet.
func TestRevueMontantCorrigeAuBudget(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { s := suivi.Brancher(a); Brancher(a, s); budget.Brancher(a) })
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/vehicules")
	marie.Post("/vehicules", map[string]string{"nom": "La Clio", "genre": "voiture", "kilometrage": "10000"})
	marie.Post("/suivi/vehicules/1/carnet", map[string]string{"libelle": "Vidange", "jour": "2026-11-10", "montant": "45", "budget": "1"})
	lire := func() (m int64, l string) {
		_ = a.DB.QueryRow(`SELECT montant, libelle FROM operations`).Scan(&m, &l)
		return
	}
	marie.Get("/budget/1")
	if c, _ := marie.Post("/budget/1", map[string]string{"montant": "54", "categorie": "transport", "jour": "2026-11-10", "libelle": "Vidange garage Martin"}); c != 200 {
		t.Fatal(c)
	}
	m, l := lire()
	paul.Get("/vehicules/1")
	c, _ := paul.Post("/suivi/carnet/1", map[string]string{"libelle": "Vidange", "jour": "2026-11-10", "montant": "45", "note": "filtre changé"})
	var note string
	_ = a.DB.QueryRow(`SELECT note FROM carnet`).Scan(&note)
	if m, l = lire(); m != 5400 {
		t.Errorf("après une note ajoutée au carnet par l'autre parent (formulaire tel quel, montant 45) : %d « %s », attendu 5400", m, l)
	}
	if c != 200 || note != "filtre changé" || l != "Vidange garage Martin" {
		t.Errorf("%d, note %q, libellé %q", c, note, l)
	}
	// Montant et jour changés au carnet : le budget suit, le libellé reste.
	paul.Post("/suivi/carnet/1", map[string]string{"libelle": "Vidange", "jour": "2026-11-12", "montant": "60"})
	var jour string
	_ = a.DB.QueryRow(`SELECT jour FROM operations`).Scan(&jour)
	if m, l = lire(); m != 6000 || l != "Vidange garage Martin" || jour != "2026-11-12" {
		t.Errorf("suite : %d %q %s", m, l, jour)
	}
}

// Le même par un enfant (il ne voit pas le montant).
func TestRevueMontantCorrigeEnfant(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { s := suivi.Brancher(a); Brancher(a, s); budget.Brancher(a) })
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/animaux")
	marie.Post("/animaux", map[string]string{"nom": "Rex", "espece": "chien"})
	marie.Post("/suivi/animaux/1/carnet", map[string]string{"libelle": "Vaccin", "jour": "2026-11-10", "montant": "45", "budget": "1"})
	marie.Get("/budget/1")
	marie.Post("/budget/1", map[string]string{"montant": "54", "categorie": "animaux", "jour": "2026-11-10", "libelle": "Vaccin"})
	var m int64
	_ = a.DB.QueryRow(`SELECT montant FROM operations`).Scan(&m)
	lea.Get("/animaux/1")
	c, _ := lea.Post("/suivi/carnet/1", map[string]string{"libelle": "Vaccin", "jour": "2026-11-10", "note": "rage"})
	_ = a.DB.QueryRow(`SELECT montant FROM operations`).Scan(&m)
	if m != 5400 {
		t.Errorf("enfant (code %d) : montant du budget %d, attendu 5400", c, m)
	}
}

// Compteur remplacé (120 km) : une vieille ligne ne ramène pas l'ancien.
func TestRevueCompteurChangeLigneCorrigee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { budget.Brancher(a); Brancher(a, suivi.Brancher(a)) })
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant().Format("2006-01-02")
	km := func() (n int64) { _ = a.DB.QueryRow("SELECT kilometrage FROM vehicules WHERE id = 1").Scan(&n); return }
	marie.Post("/vehicules", map[string]string{"nom": "Clio", "genre": "voiture", "kilometrage": "85000"})
	marie.Post("/suivi/vehicules/1/carnet", map[string]string{"libelle": "Révision", "jour": auj, "km": "86000"})
	_, _ = a.DB.Exec("UPDATE carnet SET cree_le = cree_le - 86400, jour = '2026-01-05'")
	_, _ = a.DB.Exec("UPDATE vehicules SET cree_le = cree_le - 86400") // fiche d'hier
	marie.Post("/vehicules/1", map[string]string{"nom": "Clio", "genre": "voiture", "kilometrage": "120", "kilometrage_avant": "86000"})
	if km() != 120 {
		t.Fatalf("pas baissé : %d", km())
	}
	code, _ := marie.Post("/suivi/carnet/1", map[string]string{"libelle": "Révision", "jour": "2026-01-05", "km": "86000", "note": "Garage Dupont"})
	if km() != 120 {
		t.Errorf("(%d) note ajoutée à une vieille ligne : compteur %d, attendu 120", code, km())
	}
	marie.Post("/vehicules/1", map[string]string{"nom": "Clio", "genre": "voiture", "kilometrage": "120", "kilometrage_avant": "0"})
	marie.Post("/suivi/vehicules/1/carnet", map[string]string{"libelle": "Pneus (vieille facture)", "jour": "2025-06-01", "km": "80000"})
	if km() != 120 {
		t.Errorf("vieille facture notée : compteur %d, attendu 120", km())
	}
	// Un plein d'aujourd'hui, lui, fait avancer le compteur ; corrigé, il recule.
	marie.Post("/suivi/vehicules/1/carnet", map[string]string{"libelle": "Lavage", "jour": auj, "km": "150"})
	if km() != 150 {
		t.Errorf("ligne du jour : %d", km())
	}
	marie.Post("/suivi/carnet/3", map[string]string{"libelle": "Lavage", "jour": auj, "km": "140"})
	if km() != 140 {
		t.Errorf("ligne corrigée : %d, attendu 140 (pas la vieille facture)", km())
	}
}
