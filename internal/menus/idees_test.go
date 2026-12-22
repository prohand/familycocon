// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"database/sql"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/urgence"
)

func TestIlYA(t *testing.T) {
	for n, s := range map[int]string{21: "il y a 3 semaines", 90: "il y a 3 mois", 800: "il y a plus de 2 ans"} {
		if x := ilYA(n); x != s {
			t.Errorf("%d : %s", n, x)
		}
	}
}

func TestIdeesEtAllergies(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); urgence.Brancher(a) })
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	// Prévu il y a tant de jours (retenu comme recette).
	repas := func(nom string, jours int) {
		j := auj.AddDate(0, 0, -jours).Format("2006-01-02")
		if _, err := a.Q.EnregistrerRepas(t.Context(), donnees.EnregistrerRepasParams{FamilleID: 1, Jour: j, Moment: "soir", Nom: nom, CreePar: sql.NullInt64{}, CreeLe: 1}); err != nil {
			t.Fatal(err)
		}
		if err := a.Q.RetenirRecette(t.Context(), donnees.RetenirRecetteParams{FamilleID: 1, Cle: courses.Cle(nom), Nom: nom, Ingredients: "2 œufs", VuLe: 1}); err != nil {
			t.Fatal(err)
		}
	}
	repas("Lasagnes", 90)
	repas("Ratatouille", 40)
	repas("Soupe", 5)
	repas("Curry", 60)
	repas("Curry", -40) // déjà prévu de nouveau
	bloc := func() string {
		_, p := marie.Get("/menus")
		_, p, _ = strings.Cut(p, "Pas mangé depuis longtemps")
		return p
	}
	p := bloc()
	if !strings.Contains(p, "il y a 3 mois") || strings.Contains(p, "Soupe") || strings.Contains(p, "Curry") || strings.Index(p, "Lasagnes") > strings.Index(p, "Ratatouille") {
		t.Error("idées : la plus ancienne d'abord, sans les récentes")
	}
	// Préférée : en premier.
	if _, p := marie.Post("/menus/recettes/favori", map[string]string{"cle": "ratatouille", "favori": "1"}); !strings.Contains(p, "❤️ Préférée") {
		t.Error("préférée")
	}
	if p := bloc(); strings.Index(p, "Ratatouille") > strings.Index(p, "Lasagnes") {
		t.Error("la préférée d'abord")
	}
	if _, p := marie.Get("/menus/recettes?preferees=1"); !strings.Contains(p, "Ratatouille") || strings.Contains(p, "Lasagnes") {
		t.Error("filtre des préférées")
	}
	if code, _ := marie.Post("/menus/recettes/favori", map[string]string{"cle": "rien", "favori": "1"}); code != 404 {
		t.Errorf("recette inconnue : %d", code)
	}

	// Allergies : rien tant que la fiche n'en parle pas.
	if strings.Contains(bloc(), "⚠️") {
		t.Error("alerte sans allergie")
	}
	_, p = marie.Get("/urgence/modifier")
	marie.Post("/urgence", map[string]string{"sante_2": "Allergique aux arachides", "allergies_2": "œuf", "allergies_1": ""})
	if _, p = marie.Get("/urgence"); !strings.Contains(p, "Allergies alimentaires") {
		t.Error("fiche urgence")
	}
	if _, p = marie.Get("/urgence/modifier"); !strings.Contains(p, "Surveillé dans les menus : œuf, arachide") {
		t.Error("ce qui est surveillé")
	}
	jour := auj.AddDate(0, 0, 1).Format("2006-01-02")
	if _, p = marie.Get("/menus/recettes/voir?cle=lasagne"); !strings.Contains(p, "Attention, allergie") || !strings.Contains(p, "2 œufs") {
		t.Error("fiche de la recette")
	}
	if _, p = marie.Get("/menus/recettes"); !strings.Contains(p, "⚠️ Léa : œuf") {
		t.Error("liste des recettes")
	}
	if _, p = marie.Post("/menus/"+jour+"/midi", map[string]string{"nom": "Poulet satay", "ingredients": "poulet\nbeurre de cacahuètes"}); !strings.Contains(p, "Allergie : Léa : arachide") {
		t.Error("prévenu en enregistrant")
	}
	if _, p = marie.Get("/menus?date=" + jour); !strings.Contains(p, "⚠️ Léa : arachide") {
		t.Error("semaine")
	}
	if _, p = marie.Get("/menus/" + jour + "/midi"); !strings.Contains(p, "beurre de cacahuètes »") {
		t.Error("page du repas")
	}
	if _, p = marie.Get("/menus/ingredients?nom=Lasagnes&ingredients=&ingredients_avant="); !strings.Contains(p, "Attention, allergie") || !strings.Contains(p, "2 œufs</textarea>") {
		t.Error("plat choisi dans la liste")
	}
}
