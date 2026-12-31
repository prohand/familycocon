// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Paul prévoit un repas pendant que Marie remplit le même : le sien reste.
func TestRepasPrevuEntreTemps(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	page := "/menus/" + repetition.CleJour(essai.Maintenant().AddDate(0, 0, 1)) + "/soir"
	marie.Get(page)
	paul.Post(page, map[string]string{"nom": "Raclette", "ingredients": "1 kg de fromage"})
	code, _ := marie.Post(page, map[string]string{"nom": "Soupe", "ingredients": "3 poireaux", "ingredients_avant": "", "nom_avant": ""})
	var nom string
	if err := a.DB.QueryRow("SELECT nom FROM repas").Scan(&nom); err != nil || nom != "Raclette" {
		t.Errorf("code %d, repas prévu : %q (%v), attendu « Raclette » et un message", code, nom, err)
	}
}

// Un ingrédient ajouté pendant que la page est ouverte n'est pas noté « aux
// courses » sans y être.
func TestIngredientAjouteEntreTemps(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); courses.Brancher(a) })
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	page := "/menus/" + repetition.CleJour(essai.Maintenant().AddDate(0, 0, 1)) + "/soir"
	marie.Get("/courses")
	marie.Post(page, map[string]string{"nom": "Gratin", "ingredients": "Fromage"})
	_, p := marie.Get(page)
	if !strings.Contains(p, "Ajouter aux courses") {
		t.Fatal("formulaire")
	}
	paul.Post(page, map[string]string{"nom": "Gratin", "ingredients": "Fromage\nCrème", "ingredients_avant": "Fromage"})
	marie.Post(page+"/courses", map[string]string{"choix": "1", "vus": "Fromage", "ingr": "Fromage"})
	var envoyes string
	var dans int
	if err := a.DB.QueryRow("SELECT envoyes, dans_courses FROM repas").Scan(&envoyes, &dans); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = a.DB.QueryRow("SELECT count(*) FROM produits WHERE nom LIKE 'Cr%me'").Scan(&n)
	if dans == 1 && n == 0 {
		t.Errorf("repas noté « aux courses » (envoyés : %q) mais la crème n'est pas dans la liste", envoyes)
	}
}
