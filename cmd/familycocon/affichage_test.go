// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/web"
)

// Accueil : la journée d'abord, puis le vote sur une ligne, puis le conseil
// de sécurité. Chaque page de module porte la couleur de sa tuile.
func TestOrdreDeLAccueilEtCouleurs(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Post("/agenda", map[string]string{"titre": "Fête du quartier", "date": jour, "journee": "1"})
	marie.Post("/sondages", map[string]string{"question": "On mange quoi ?", "choix": "Pizza\nTacos"})

	_, page := marie.Get("/")
	avant := -1
	for _, x := range []string{"Fête du quartier", `<details class="votez"`, "Protégez votre compte"} {
		i := strings.Index(page, x)
		if i <= avant {
			t.Fatalf("« %s » absent ou mal placé (%d, attendu après %d)", x, i, avant)
		}
		avant = i
	}
	css, err := web.Fichiers.ReadFile("statique/app.css")
	if err != nil {
		t.Fatal(err)
	}
	classes := regexp.MustCompile(`class="tuile (?:petite )?(\w+)" href="(/[\w/-]+)"`).FindAllStringSubmatch(page, -1)
	if len(classes) < 10 {
		t.Fatalf("%d tuiles trouvées", len(classes))
	}
	for _, m := range classes {
		_, p := marie.Get(m[2])
		c := regexp.MustCompile(`<main class="conteneur (page-\w+)"`).FindStringSubmatch(p)
		if c == nil || !strings.Contains(string(css), "."+c[1]+" {") {
			t.Errorf("%s : pas de couleur de module %v", m[2], c)
		}
	}
}
