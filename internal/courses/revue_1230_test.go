// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/essai"
)

// « Annuler » une dépense déjà retirée : son numéro sert à une autre.
func TestRevueAnnulerAutreOperation(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); budget.Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/courses/liste/1")
	marie.Get("/courses")
	marie.Post("/courses/liste/1/produits", map[string]string{"produit": "Pain"})
	marie.Post("/courses/produit/1/cocher", map[string]string{"pris": "1"})
	marie.Htmx = true
	marie.Post("/courses/liste/1/budget", map[string]string{"montant": "20", "libelle": "Courses", "retirer": "1"})
	u := essai.Trouver(t, marie.EnTetes.Get("HX-Trigger")+marie.EnTetes.Get("HX-Trigger-After-Swap"), `(/annuler/[A-Za-z0-9_-]+)`)
	marie.Htmx = false
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/1")
	marie.Post("/budget/1/supprimer", nil)
	marie.Post("/budget", map[string]string{"montant": "800", "categorie": "logement", "jour": jour, "libelle": "Loyer"})
	c, _ := marie.Post(u, nil)
	var n int
	_ = a.DB.QueryRow(`SELECT count(*) FROM operations WHERE libelle = 'Loyer'`).Scan(&n)
	if n != 1 {
		t.Errorf("Annuler (code %d) a supprimé le loyer", c)
	}
}

// Quantités en deux nombres : le nom du produit reste entier.
func TestRevueDeuxNombres(t *testing.T) {
	for saisie, veut := range map[string][2]string{
		"2 à 3 oignons":            {"Oignons", "3"},
		"4 ou 5 tomates":           {"Tomates", "5"},
		"2-3 carottes":             {"Carottes", "3"},
		"200 g à 250 g de farine":  {"Farine", "250 g"},
		"200 g à 250 de farine":    {"Farine", "250 g"},
		"200g-250g de farine":      {"Farine", "250 g"},
		"500 g à 1 kg de veau":     {"Veau", "1 kg"},
		"1 à 1 1/2 oignon":         {"Oignon", "1 1/2"},
		"2 kg 500 de veau":         {"Veau", "2,5 kg"},
		"1 kg 250 g de veau":       {"Veau", "1,25 kg"},
		"1 l 500 d'eau":            {"Eau", "1,5 l"},
		"2 kg 000 de veau":         {"Veau", "2 kg"},
		"1 l 100 % pur jus":        {"100 % pur jus", "1 l"},
		"1 500 g de farine":        {"Farine", "1500 g"},
		"7 à la maison":            {"À la maison", "7"},
		"2 baguettes":              {"Baguettes", "2"},
		"Yaourt 0-3 ans":           {"Yaourt 0-3 ans", ""},
		"1 kg de pommes ou poires": {"Pommes ou poires", "1 kg"},
		"2 kg 5 fruits":            {"5 fruits", "2 kg"},
	} {
		if nom, q := Analyser(saisie); nom != veut[0] || q != veut[1] {
			t.Errorf("%q : %q, %q ; attendu %q", saisie, nom, q, veut)
		}
	}
}
