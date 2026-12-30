// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"slices"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
	"familycocon/internal/reserves"
)

func produitsListe(t *testing.T, a *appli.App) []string {
	t.Helper()
	r, err := a.DB.Query(`SELECT nom || ' = ' || quantite FROM produits ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out []string
	for r.Next() {
		var s string
		if err := r.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestRevueFourchettesAuxCourses(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/menus/recettes")
	marie.Post("/menus/"+jour+"/midi", map[string]string{"nom": "Rôti", "ingredients": "2 à 3 oignons\n2 kg 500 de veau\n200 g à 250 g de farine\n4 ou 5 tomates"})
	marie.Post("/menus/"+jour+"/midi/courses", nil)
	l := produitsListe(t, a)
	for _, veut := range []string{"Oignons = 3", "Veau = 2,5 kg", "Farine = 250 g", "Tomates = 5"} {
		if !slices.Contains(l, veut) {
			t.Errorf("%q absent de %q", veut, l)
		}
	}
}

// Lait périmé depuis 20 jours en réserve : il faut en racheter.
func TestRevuePerimeEnReserve(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { brancher(a); reserves.Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "1", "limite": essai.Maintenant().AddDate(0, 0, -20).Format("2006-01-02")})
	marie.Post("/menus/"+jour+"/midi", map[string]string{"nom": "Crêpes", "ingredients": "1 l de lait\nFarine"})
	marie.Post("/menus/semaine/courses", map[string]string{"date": jour})
	if l := produitsListe(t, a); len(l) != 2 {
		t.Errorf("aux courses : %q (le lait périmé compte comme « déjà en réserve »)", l)
	}
}

// Repas pour 8, recette pour 4 : une quantité écrite à la main reste.
func TestRevueQuantiteEcriteALaMain(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); reserves.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 2).Format("2006-01-02")
	marie.Get("/menus/recettes")
	marie.Post("/menus/recettes", map[string]string{"nom": "Pâtes", "personnes": "4", "ingredients": "400 g de pâtes"})
	marie.Post("/menus/recettes/prevoir", map[string]string{"cle": courses.Cle("Pâtes"), "jour": jour, "moment": "soir", "pour": "8"})
	lire := func() (s string, n int) {
		a.DB.QueryRow("SELECT ingredients, personnes FROM repas").Scan(&s, &n)
		return
	}
	s, n := lire()
	code, _ := marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Pâtes", "ingredients": "400 g de pâtes", "ingredients_avant": s})
	if s, n = lire(); s != "400 g de pâtes" {
		t.Errorf("(%d) écrit « 400 g de pâtes », enregistré %q (pour %d)", code, s, n)
	}
	// La page a remis la recette (nom changé puis rechangé) : adaptée pour 8.
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Pâtes", "ingredients": "400 g de pâtes", "ingredients_avant": "400 g de pâtes"})
	if s, n = lire(); s != "800 g de pâtes" {
		t.Errorf("recette remise : %q (pour %d)", s, n)
	}
}
