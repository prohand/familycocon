// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"testing"

	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Nom du plat changé et enregistré d'un coup : la recette du nouveau plat ne
// reçoit pas les ingrédients de l'ancien. Plat repris avec sa recette telle
// quelle : elle n'est pas changée par les quantités du repas.
func TestRecetteJamaisEcrasee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/menus/recettes")
	recette := func(nom string) string {
		rec, err := a.Q.RecetteParCle(t.Context(), donnees.RecetteParCleParams{FamilleID: 1, Cle: courses.Cle(nom)})
		if err != nil {
			t.Fatal(nom, err)
		}
		return rec.Ingredients
	}
	marie.Post("/menus/recettes", map[string]string{"nom": "Lasagnes", "personnes": "4", "ingredients": "Pâtes\n500 g de bœuf"})
	marie.Post("/menus/recettes", map[string]string{"nom": "Soupe", "personnes": "4", "ingredients": "Poireaux"})
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe"})
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Lasagnes", "ingredients": "Poireaux", "ingredients_avant": "Poireaux"})
	if s := recette("Lasagnes"); s != "Pâtes\n500 g de bœuf" {
		t.Errorf("recette écrasée : %q", s)
	}
	// Un plat inconnu garde ce qui est écrit.
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Gratin", "ingredients": "Pâtes", "ingredients_avant": "Pâtes"})
	if s := recette("Gratin"); s != "Pâtes" {
		t.Errorf("nouveau plat : %q", s)
	}
}

func TestPlageAvecDeuxUnites(t *testing.T) {
	for ligne, attendu := range map[string]string{
		"200 g à 250 g de farine": "400 g à 500 g de farine",
		"200 à 250 g de farine":   "400 à 500 g de farine",
		"1 kg ou 2 kg de pommes":  "2 kg ou 4 kg de pommes",
		"200 g de farine":         "400 g de farine",
		"500 g à 1 kg de poires":  "1000 g à 2 kg de poires",
		"50 cl à 1 l de lait":     "100 cl à 2 l de lait",
		"2 kg 500 de veau":        "5 kg de veau",
		"1 kg 200 g de veau":      "2,4 kg de veau",
		"1 kg 500":                "3 kg",
		"1 l 500 ml de lait":      "3 l de lait",
		"200 g ou 1 verre de riz": "400 g ou 1 verre de riz",
	} {
		if s := adapterLigne(ligne, 4, 8); s != attendu {
			t.Errorf("%q : %q, attendu %q", ligne, s, attendu)
		}
	}
}
