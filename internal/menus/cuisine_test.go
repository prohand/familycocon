// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"slices"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
	"familycocon/internal/reserves"
)

func TestMemeProduit(t *testing.T) {
	for _, x := range []struct {
		a, b string
		oui  bool
	}{
		{"Crème", "crème fraîche", true}, {"Pommes", "pomme", true}, {"lait demi-écrémé", "Lait", true}, {"pomme", "Pommes de terre", false},
		{"lait", "lait de coco", false}, {"riz", "rizotto", false}, {"huile", "huile d'olive", false}, {"", "lait", false},
	} {
		if memeProduit(courses.Cle(x.a), courses.Cle(x.b)) != x.oui {
			t.Errorf("%s / %s", x.a, x.b)
		}
	}
}

func TestEtapesRecette(t *testing.T) {
	for nom, x := range map[string]struct {
		texte string
		veut  []string
	}{
		"vide":       {" \n\n", nil},
		"lignes":     {"Couper.\n\nCuire.\r\nServir.", []string{"Couper.", "Cuire.", "Servir."}},
		"numéros":    {"Four à 180.\n1. Couper\nen dés\n2. Cuire", []string{"Four à 180.", "Couper\nen dés", "Cuire"}},
		"titre":      {"# La pâte\nMélanger\n- œufs\n- lait\n# Fin", []string{"# La pâte\nMélanger\n- œufs\n- lait", "# Fin"}},
		"quantité 1": {"1.5 l d'eau\nBouillir", []string{"1.5 l d'eau", "Bouillir"}},
	} {
		if l := etapesRecette(x.texte); !slices.Equal(l, x.veut) {
			t.Errorf("%s : %q", nom, l)
		}
	}
}

func TestCuisinerCeQuOnA(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a); reserves.Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := func(j int) string { return essai.Maintenant().AddDate(0, 0, j).Format("2006-01-02") }
	marie.Post("/menus/recettes", map[string]string{"nom": "Gratin", "personnes": "4", "ingredients": "1 kg de pommes de terre\n50 cl de crème\nSel", "preparation": "1. Couper <fin>\n2. Cuire"})
	marie.Post("/menus/recettes", map[string]string{"nom": "Riz au lait", "ingredients": "Riz\n1 l de lait"})
	marie.Post("/menus/recettes", map[string]string{"nom": "Tarte", "ingredients": "Pommes"})
	if _, p := marie.Get("/menus/recettes"); strings.Contains(p, "Avec ce qu") {
		t.Error("filtre sans réserve")
	}
	marie.Post("/reserves", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "1"})
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "1"})
	marie.Post("/reserves", map[string]string{"nom": "Crème fraîche", "lieu": "frigo", "nombre": "1", "limite": jour(1)})
	marie.Post("/reserves", map[string]string{"nom": "Pommes", "lieu": "frigo", "nombre": "1", "limite": jour(-1)})
	_, p := marie.Get("/menus/recettes?maison=1")
	if g, r := strings.Index(p, "Gratin"), strings.Index(p, "Riz au lait"); g < 0 || r < g {
		t.Errorf("ce qui est à finir d'abord : %d %d", g, r)
	}
	if strings.Contains(p, "Tarte") {
		t.Error("date dépassée : pas une idée de repas")
	}
	if !strings.Contains(p, "à finir : Crème") || !strings.Contains(p, "à acheter : Pommes de terre<") || !strings.Contains(p, "tout est à la maison") {
		t.Errorf("détail : %s", p)
	}
	if _, p := marie.Get("/reserves"); !strings.Contains(p, "/menus/recettes?maison=1") {
		t.Error("lien depuis les réserves")
	}

	// Pas à pas.
	if _, p := marie.Get("/menus/recettes/voir?cle=gratin&pour=8"); !strings.Contains(p, "/menus/recettes/cuisiner?cle=gratin&amp;pour=8") {
		t.Error("bouton de la fiche")
	}
	_, p = marie.Get("/menus/recettes/cuisiner?cle=gratin&pour=8")
	if !strings.Contains(p, "data-ecran-allume") || !strings.Contains(p, "2 kg de pommes de terre") || !strings.Contains(p, "etape=1&amp;pour=8") {
		t.Errorf("ingrédients : %s", p)
	}
	if _, p = marie.Get("/menus/recettes/cuisiner?cle=gratin&etape=1"); !strings.Contains(p, "Étape 1 sur 2") || !strings.Contains(p, "Couper &lt;fin&gt;") || strings.Contains(p, "prêt !") {
		t.Errorf("étape : %s", p)
	}
	if _, p = marie.Get("/menus/recettes/cuisiner?cle=gratin&etape=99"); !strings.Contains(p, "Étape 2 sur 2") || !strings.Contains(p, "prêt !") {
		t.Error("dernière étape")
	}
	if code, _ := marie.Get("/menus/recettes/cuisiner?cle=rien"); code != 404 {
		t.Errorf("inconnue : %d", code)
	}
}
