// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"html"
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// « Fish & chips » : les boutons − et + (envoyés par htmx) retrouvent la recette.
func TestPersonnesNomSpecial(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/menus/recettes")
	_, p := marie.Post("/menus/recettes", map[string]string{"nom": "Fish & chips + sauce", "personnes": "4", "ingredients": "200 g de cabillaud"})
	u, err := url.Parse(html.UnescapeString(essai.Trouver(t, p, `hx-get="(/menus/recettes/voir[^"]*pour=5)"`)))
	if err != nil || u.Query().Get("cle") != courses.Cle("Fish & chips + sauce") {
		t.Fatalf("bouton + : %q %v", u, err)
	}
	marie.Htmx = true
	if code, p := marie.Get(u.String()); code != 200 || !strings.Contains(p, "250 g de cabillaud") {
		t.Errorf("pour 5 : %d", code)
	}
}

// Recette complétée après avoir prévu le plat : enregistrer de nouveau le
// repas, sans toucher à ses ingrédients, ne remet pas l'ancienne recette.
func TestRepasInchangeGardeRecette(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/menus/recettes")
	cle := courses.Cle("Lasagnes")
	recette := func() string {
		t.Helper()
		rec, err := a.Q.RecetteParCle(t.Context(), donnees.RecetteParCleParams{FamilleID: 1, Cle: cle})
		if err != nil {
			t.Fatal(err)
		}
		return rec.Ingredients
	}
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "lasagnes", "ingredients": "Pâtes"})
	marie.Post("/menus/recettes/modifier", map[string]string{"cle": cle, "nom": "Lasagnes", "ingredients": "Pâtes\n500 g de bœuf\nBéchamel"})
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Lasagnes", "ingredients": "Pâtes"})
	if s := recette(); !strings.Contains(s, "Béchamel") {
		t.Errorf("recette revenue en arrière : %q", s)
	}
	// Ingrédients changés dans le repas : la recette suit, comme avant.
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Lasagnes", "ingredients": "Pâtes\nÉpinards"})
	if s := recette(); s != "Pâtes\nÉpinards" {
		t.Errorf("recette pas suivie : %q", s)
	}
}
