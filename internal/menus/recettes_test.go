// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Semaine en cours : les jours déjà passés sont repliés ; une semaine
// passée reste entière.
func TestJoursPasses(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	maintenant := essai.Maintenant()
	_, page := marie.Get("/menus")
	if maintenant.Weekday() == time.Monday {
		if strings.Contains(page, `class="jours-passes"`) {
			t.Fatal("lundi : aucun jour passé à replier")
		}
	} else {
		hier := maintenant.AddDate(0, 0, -1)
		attendu := "passé"
		if maintenant.Weekday() != time.Tuesday {
			attendu = "passés"
		}
		if !strings.Contains(page, `class="jours-passes"`) || !strings.Contains(page, "Lundi") || !strings.Contains(page, attendu+" ▸") ||
			strings.Count(page, "jour-menu passe") != (int(maintenant.Weekday())+6)%7 {
			t.Fatalf("jours passés (hier %s) :\n%s", hier.Format("2006-01-02"), page)
		}
		if !strings.Contains(page, "jour-menu aujourdhui\"") {
			t.Fatal("le jour courant ne doit pas être replié")
		}
	}
	_, page = marie.Get("/menus?date=" + maintenant.AddDate(0, 0, -14).Format("2006-01-02"))
	if strings.Contains(page, `class="jours-passes"`) || strings.Contains(page, "jour-menu passe") {
		t.Fatal("semaine passée repliée")
	}
}

// « ＋ Recette » sans repas, préparation mise en forme, « Prévoir ce plat ».
func TestNouvelleRecetteEtPrevoir(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, page := marie.Get("/menus/recettes"); !strings.Contains(page, `href="/menus/recettes/nouvelle"`) {
		t.Fatal("bouton « ＋ Recette » absent")
	}
	if _, page := marie.Get("/menus/recettes/nouvelle"); !strings.Contains(page, `name="preparation"`) || !strings.Contains(page, "data-riche") {
		t.Fatal("formulaire de recette sans préparation")
	}
	code, page := marie.Post("/menus/recettes", map[string]string{"nom": "Gratin dauphinois",
		"ingredients": "1 kg de pommes de terre\n50 cl de crème", "preparation": "Cuire **1 heure** à 180°."})
	if code != 200 || !strings.Contains(page, "Gratin dauphinois") || !strings.Contains(page, "<strong>1 heure</strong>") ||
		!strings.Contains(page, "jamais prévu") || !strings.Contains(page, "<li>50 cl de crème</li>") {
		t.Fatalf("recette créée : %d\n%s", code, page)
	}
	// Même nom : refusé, rien d'écrasé.
	if code, _ := marie.Post("/menus/recettes", map[string]string{"nom": "gratin DAUPHINOIS"}); code != http.StatusConflict {
		t.Fatalf("doublon accepté : %d", code)
	}
	if code, _ := marie.Post("/menus/recettes", map[string]string{"nom": "Long", "preparation": strings.Repeat("a", 5001)}); code != http.StatusBadRequest {
		t.Fatalf("préparation trop longue acceptée : %d", code)
	}
	cle := essai.Trouver(t, page, `name="cle" value="([^"]+)"`)
	// Prévoir ce plat : le repas est rempli, la recette comptée.
	code, page = marie.Post("/menus/recettes/prevoir", map[string]string{"cle": cle, "jour": "2026-12-02", "moment": "soir"})
	if code != 200 || !strings.Contains(page, "Gratin dauphinois") || !strings.Contains(page, "2 ingrédients") {
		t.Fatalf("prévoir : %d", code)
	}
	if _, page := marie.Get("/menus/recettes"); !strings.Contains(page, "prévu 1 fois") {
		t.Fatal("recette prévue non comptée")
	}
	// Repas déjà prévu : pas écrasé.
	marie.Post("/menus/recettes", map[string]string{"nom": "Soupe"})
	_, page = marie.Get("/menus/recettes")
	soupe := essai.Trouver(t, page, `voir\?cle=(soupe)"`)
	if code, _ := marie.Post("/menus/recettes/prevoir", map[string]string{"cle": soupe, "jour": "2026-12-02", "moment": "soir"}); code != http.StatusConflict {
		t.Fatalf("repas écrasé : %d", code)
	}
	if code, _ := marie.Post("/menus/recettes/prevoir", map[string]string{"cle": soupe, "jour": "2026-12-02", "moment": "gouter"}); code != http.StatusBadRequest {
		t.Fatalf("repas inconnu accepté : %d", code)
	}
	// La préparation se lit aussi sur la page du repas.
	if _, page := marie.Get("/menus/2026-12-02/soir"); !strings.Contains(page, "<strong>1 heure</strong>") {
		t.Fatal("préparation absente de la page du repas")
	}
	// Modifier : la préparation suit, même renommée.
	if _, page := marie.Get("/menus/recettes/modifier?cle=" + url.QueryEscape(cle)); !strings.Contains(page, "Cuire **1 heure**") {
		t.Fatalf("formulaire de modification :\n%s", page)
	}
	marie.Post("/menus/recettes/modifier", map[string]string{"cle": cle, "nom": "Gratin du dimanche",
		"ingredients": "Pommes de terre", "preparation": "_Au four_"})
	if _, page := marie.Get("/menus/recettes/voir?cle=" + url.QueryEscape("gratin du dimanche")); !strings.Contains(page, "Gratin du dimanche") || !strings.Contains(page, "<em>Au four</em>") {
		t.Fatal("préparation non modifiée")
	}
	if code, _ := marie.Get("/menus/recettes/modifier?cle=inconnue"); code != http.StatusNotFound {
		t.Fatalf("recette inconnue : %d", code)
	}
	// Un enfant crée et prévoit aussi (tout le monde propose un plat).
	lea := essai.Enfant(t, srv, marie, "Léa")
	lea.Get("/menus/recettes")
	if code, _ := lea.Post("/menus/recettes", map[string]string{"nom": "Crêpes"}); code != 200 {
		t.Fatalf("recette d'un enfant : %d", code)
	}
}

// Renommer une recette avec le nom d'une autre : refusé (rien n'est écrasé
// ni supprimé), pour un parent comme pour un enfant.
func TestRenommerVersNomPris(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/menus/recettes")
	marie.Post("/menus/recettes", map[string]string{"nom": "Gratin", "ingredients": "Pommes de terre", "preparation": "Au four"})
	marie.Post("/menus/recettes", map[string]string{"nom": "Soupe", "ingredients": "Poireaux"})
	for _, n := range []*essai.Navigateur{lea, marie} {
		n.Get("/menus/recettes")
		code, page := n.Post("/menus/recettes/modifier", map[string]string{"cle": "soupe", "nom": "GRATIN", "ingredients": "Eau"})
		if code != http.StatusConflict || !strings.Contains(page, "Une recette porte déjà ce nom") {
			t.Fatalf("renommage vers un nom pris : %d", code)
		}
	}
	var ingr, prep string
	if err := a.DB.QueryRow(`SELECT ingredients, preparation FROM recettes WHERE cle = 'gratin'`).Scan(&ingr, &prep); err != nil || ingr != "Pommes de terre" || prep != "Au four" {
		t.Fatalf("gratin écrasé : %q %q %v", ingr, prep, err)
	}
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM recettes WHERE cle = 'soupe'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("soupe supprimée : %d %v", n, err)
	}
}

// Page Recettes : préférées d'abord, puis par lettre (accents compris) si la
// liste est longue ; recherche dans les noms et les ingrédients.
func TestRecettesClassees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	ajouter := func(nom, ingredients string, favori int) {
		t.Helper()
		if _, err := a.DB.Exec(`INSERT INTO recettes (famille_id, cle, nom, ingredients, vu_le, favori) VALUES (1, ?, ?, ?, 1, ?)`,
			strings.ToLower(nom), nom, ingredients, favori); err != nil {
			t.Fatal(err)
		}
	}
	ordre := func(p string, textes ...string) {
		t.Helper()
		for _, x := range textes {
			i := strings.Index(p, x)
			if i < 0 {
				t.Fatalf("« %s » absent ou mal placé (attendu : %q)", x, textes)
			}
			p = p[i+len(x):]
		}
	}
	const titre = `<h2 class="titre-groupe">`
	ajouter("Zarzuela", "poisson", 0)
	ajouter("Épinards", "crème", 0)
	_, p := marie.Get("/menus/recettes")
	ordre(p, "Épinards", "Zarzuela")
	if strings.Contains(p, titre) {
		t.Fatal("titres sur une liste courte sans préférée")
	}
	ajouter("Tarte", "pommes", 1)
	_, p = marie.Get("/menus/recettes")
	ordre(p, titre+"❤️ Préférées", "Tarte", titre+"Les autres", "Épinards", "Zarzuela")

	for _, nom := range []string{"Dahl", "Endives", "Far", "Gratin", "Hachis", "Lasagnes", "Moules", "Nouilles", "3 fromages"} {
		ajouter(nom, "", 0)
	}
	_, p = marie.Get("/menus/recettes")
	ordre(p, "Préférées", "Tarte", titre+"#", "3 fromages", titre+"D", "Dahl", titre+"E", "Endives", "Épinards", titre+"F", titre+"Z", "Zarzuela")
	if n := strings.Count(p, titre+"E<"); n != 1 {
		t.Fatalf("%d titres « E »", n)
	}
	// Recherche sans accent, dans les ingrédients aussi ; pas de titres.
	_, p = marie.Get("/menus/recettes?q=CREME")
	if !strings.Contains(p, "Épinards") || strings.Contains(p, "Zarzuela") || strings.Contains(p, titre) || !strings.Contains(p, `value="CREME"`) {
		t.Fatalf("recherche :\n%s", p)
	}
	if _, p = marie.Get("/menus/recettes?q=pommes&preferees=1"); !strings.Contains(p, "Tarte") || !strings.Contains(p, `name="preferees" value="1"`) {
		t.Fatal("recherche dans les préférées")
	}
	if _, p = marie.Get("/menus/recettes?q=%3Cb%3Ezzz"); !strings.Contains(p, "Aucune recette avec « &lt;b&gt;zzz »") {
		t.Fatal("recherche sans résultat")
	}
}
