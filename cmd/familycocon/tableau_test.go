// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// Tableau de cuisine : le jour (événements, repas, tâches, courses) pour un
// membre connecté normalement ; un enfant n'y voit ni les modules qui lui
// sont cachés ni les tâches privées ou « parents seulement » ; la page se
// recharge par le temps réel.
func TestTableauCuisine(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant().Format("2006-01-02")

	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": auj, "heure_debut": "17:30", "lieu": "Gymnase"})
	marie.Get("/menus/" + auj + "/soir")
	marie.Post("/menus/"+auj+"/soir", map[string]string{"nom": "Gratin dauphinois"})
	marie.Get("/taches")
	marie.Post("/taches", map[string]string{"titre": "Vider le lave-vaisselle", "repetition": "jour"})
	marie.Post("/taches", map[string]string{"titre": "Cadeau surprise", "repetition": "jour", "visibilite": "privee"})
	marie.Post("/taches", map[string]string{"titre": "Declarer les impots", "repetition": "jour", "visibilite": "parents"})
	_, page := marie.Get("/courses")
	liste := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)
	marie.Post("/courses/liste/"+liste+"/produits", map[string]string{"produit": "2 baguettes"})

	// Le lien depuis Moi.
	if _, page = marie.Get("/moi"); !strings.Contains(page, `href="/tableau"`) {
		t.Fatal("lien vers le tableau absent de Moi")
	}
	code, page := marie.Get("/tableau")
	if code != 200 {
		t.Fatalf("tableau : %d", code)
	}
	for _, attendu := range []string{"data-tableau", "data-horloge", "every 300s", "maj from:body",
		"Judo", "Gymnase", "Gratin dauphinois", "à prévoir", "Vider le lave-vaisselle", "Cadeau surprise",
		"Declarer les impots", "Baguettes"} {
		if !strings.Contains(page, attendu) {
			t.Fatalf("%q absent du tableau de Marie :\n%s", attendu, page)
		}
	}

	// Léa : courses cachées par un parent.
	visibles := map[string]string{}
	for _, m := range appli.Catalogue {
		if m.Cle != "courses" {
			visibles["module_"+m.Cle] = "1"
		}
	}
	_, fam := marie.Get("/famille")
	idLea := essai.Trouver(t, fam, `/famille/membres/(\d+)/modules`)
	marie.Post("/famille/membres/"+idLea+"/modules", visibles)
	_, page = lea.Get("/tableau")
	if !strings.Contains(page, "Judo") || !strings.Contains(page, "Gratin dauphinois") || !strings.Contains(page, "Vider le lave-vaisselle") {
		t.Fatalf("tableau de Léa incomplet :\n%s", page)
	}
	for _, interdit := range []string{"Baguettes", "Cadeau surprise", "Declarer les impots", "🛒 Courses"} {
		if strings.Contains(page, interdit) {
			t.Fatalf("%q montré à Léa", interdit)
		}
	}

	// Sans session : la connexion.
	if _, page = essai.NouveauNavigateur(t, srv).Get("/tableau"); strings.Contains(page, "Judo") {
		t.Fatal("tableau lisible sans session")
	}
}
