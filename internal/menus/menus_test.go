// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

func brancher(a *appli.App) {
	courses.Brancher(a)
	Brancher(a)
}

func TestMenusEtCourses(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	paris, _ := time.LoadLocation("Europe/Paris")
	jour := time.Now().In(paris).Format("2006-01-02")

	marie.Get("/menus/" + jour + "/soir")
	code, page := marie.Post("/menus/"+jour+"/soir", map[string]string{
		"nom": "Gratin dauphinois", "ingredients": "1 kg de pommes de terre\n- 50 cl de crème\n\nGruyère râpé",
	})
	if code != 200 || !strings.Contains(page, "Gratin dauphinois") || !strings.Contains(page, "3 ingrédients") {
		t.Fatalf("enregistrement : %d", code)
	}
	if code, _ := marie.Post("/menus/"+jour+"/gouter", map[string]string{"nom": "X"}); code != http.StatusNotFound {
		t.Fatalf("créneau inconnu accepté : %d", code)
	}
	// Accueil (le soir) ou « à prévoir » (le midi) : la tuile parle des menus.
	if _, page := marie.Get("/"); !strings.Contains(page, "Ce soir : Gratin dauphinois") && !strings.Contains(page, "Ce midi : à prévoir") {
		t.Fatal("résumé de la tuile Menus")
	}
	// Ingrédients aux courses.
	marie.Htmx = true
	code, frag := marie.Post("/menus/"+jour+"/soir/courses", nil)
	if code != 200 || !strings.Contains(frag, "🛒✓") {
		t.Fatalf("aux courses : %d\n%s", code, frag)
	}
	marie.Htmx = false
	_, page = marie.Get("/courses")
	for _, p := range []string{"Pommes de terre", "Crème", "Gruyère râpé"} {
		if !strings.Contains(page, p) {
			t.Errorf("%s absent des courses", p)
		}
	}
	if !strings.Contains(page, "1 kg") {
		t.Error("quantité perdue")
	}

	// Recette retenue : le lendemain, sans ingrédients, ils reviennent.
	demain := time.Now().In(paris).AddDate(0, 0, 1).Format("2006-01-02")
	marie.Get("/menus/" + demain + "/midi")
	marie.Post("/menus/"+demain+"/midi", map[string]string{"nom": "gratin dauphinois"})
	_, page = marie.Get("/menus/" + demain + "/midi")
	if !strings.Contains(page, "50 cl de crème") {
		t.Fatal("ingrédients de la recette non repris")
	}
	// Toute la semaine aux courses : seul le repas pas encore ajouté compte.
	marie.Htmx = true
	if _, frag := marie.Post("/menus/semaine/courses", map[string]string{"date": demain}); strings.Contains(frag, "Tous les ingrédients de la semaine") {
		t.Fatal("bouton « semaine » encore là après ajout")
	}
}

func TestEnfantNeVidePas(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	jour := time.Now().Format("2006-01-02")
	lea.Get("/menus/" + jour + "/midi")
	if code, _ := lea.Post("/menus/"+jour+"/midi", map[string]string{"nom": "Pâtes au pesto"}); code != 200 {
		t.Fatalf("un enfant peut proposer un plat : %d", code)
	}
	if code, _ := lea.Post("/menus/"+jour+"/midi/vider", nil); code != http.StatusForbidden {
		t.Fatalf("vidage par un enfant : %d", code)
	}
}

// Revue : un ingrédient trop long est refusé à l'enregistrement, et un
// double envoi de « aux courses » n'ajoute les ingrédients qu'une fois.
func TestIngredientsLongsEtDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := "2026-11-24"
	marie.Get("/menus/" + jour + "/soir")
	long := strings.Repeat("a", 81)
	if code, _ := marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "Poireaux\n" + long}); code != http.StatusBadRequest {
		t.Fatalf("ingrédient de 81 caractères accepté : %d", code)
	}
	if code, _ := marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "Poireaux\nCarottes"}); code != 200 {
		t.Fatalf("enregistrement : %d", code)
	}
	// Ancienne donnée (enregistrée avant la limite) : la ligne trop longue
	// est ignorée, sans erreur ni doublon.
	if _, err := a.DB.Exec(`UPDATE repas SET ingredients = ?`, "Poireaux\n"+long+"\nCarottes"); err != nil {
		t.Fatal(err)
	}
	marie.Htmx = true
	for i := range 2 {
		if code, _ := marie.Post("/menus/"+jour+"/soir/courses", nil); code != 200 {
			t.Fatalf("aux courses (envoi %d) : %d", i+1, code)
		}
	}
	// Bouton « semaine » juste après : rien de plus.
	marie.Post("/menus/semaine/courses", map[string]string{"date": jour})
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("produits aux courses : %d (attendu 2) %v", n, err)
	}
	// Année hors bornes : créneau inconnu.
	marie.Htmx = false
	if code, _ := marie.Get("/menus/9999-01-01/soir"); code != http.StatusNotFound {
		t.Fatalf("année 9999 acceptée : %d", code)
	}
}

// Recette connue : ses ingrédients reviennent ; cases « déjà à la maison » ;
// semaine reprise ; page Recettes.
func TestRecettesEtSemaine(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		Brancher(a)
		courses.Brancher(a)
	})
	marie := essai.Famille(t, srv)
	marie.Get("/menus/2026-11-16/soir")
	marie.Post("/menus/2026-11-16/soir", map[string]string{"nom": "Gratin", "ingredients": "1 kg de pommes de terre\n50 cl de crème\nGruyère"})
	marie.Htmx = true
	if _, frag := marie.Get("/menus/ingredients?nom=gratin&ingredients="); !strings.Contains(frag, "50 cl de crème") {
		t.Fatalf("ingrédients de la recette non remplis :\n%s", frag)
	}
	marie.Htmx = false
	// Seulement la crème aux courses.
	marie.PostValeurs("/menus/2026-11-16/soir/courses", url.Values{"choix": {"1"}, "ingr": {"50 cl de crème"}})
	if _, page := marie.Get("/courses"); !strings.Contains(page, "Crème") || strings.Contains(page, "Pommes de terre") {
		t.Fatalf("ingrédients choisis :\n%s", page)
	}
	// Semaine suivante : reprise de la semaine dernière.
	marie.Post("/menus/semaine/reprendre", map[string]string{"date": "2026-11-23"})
	if _, page := marie.Get("/menus?date=2026-11-23"); !strings.Contains(page, "Gratin") {
		t.Fatal("semaine dernière non reprise")
	}
	if _, page := marie.Get("/menus/recettes"); !strings.Contains(page, "Gratin") || !strings.Contains(page, "3 ingrédients") {
		t.Fatalf("page Recettes :\n%s", page)
	}
	marie.Post("/menus/recettes/oublier", map[string]string{"cle": essai.Trouver(t, mustPage(marie, "/menus/recettes"), `name="cle" value="([^"]+)"`)})
	if _, page := marie.Get("/menus/recettes"); strings.Contains(page, "Gratin") {
		t.Fatal("recette non oubliée")
	}
}

func mustPage(n *essai.Navigateur, chemin string) string {
	_, p := n.Get(chemin)
	return p
}

// Ingrédients envoyés dans la liste choisie (et retenue pour la suite).
func TestListeChoisie(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		Brancher(a)
		courses.Brancher(a)
	})
	marie := essai.Famille(t, srv)
	marie.Get("/courses")
	marie.Post("/courses/listes", map[string]string{"nom": "Drive"})
	var drive string
	if err := a.DB.QueryRow(`SELECT id FROM listes WHERE nom = 'Drive'`).Scan(&drive); err != nil {
		t.Fatal(err)
	}
	marie.Post("/menus/2026-11-16/midi", map[string]string{"nom": "Crêpes", "ingredients": "Farine\nLait"})
	if _, page := marie.Get("/menus/2026-11-16/midi"); !strings.Contains(page, `<option value="`+drive+`"`) {
		t.Fatal("choix de la liste absent")
	}
	marie.PostValeurs("/menus/2026-11-16/midi/courses", url.Values{"choix": {"1"}, "ingr": {"Farine", "Lait"}, "liste": {drive}})
	if _, page := marie.Get("/courses/liste/" + drive); !strings.Contains(page, "Farine") {
		t.Fatal("ingrédients absents de la liste choisie")
	}
	marie.Post("/menus/2026-11-17/soir", map[string]string{"nom": "Soupe", "ingredients": "Poireaux"})
	if _, page := marie.Get("/menus/2026-11-17/soir"); !strings.Contains(page, `<option value="`+drive+`" selected>`) {
		t.Fatal("liste choisie non retenue")
	}
}

// Résumé de la semaine : les créneaux (midi et soir) sans plat.
func TestMenusSemaine(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lundi := essai.Maintenant().AddDate(0, 0, 7)
	lundi = time.Date(lundi.Year(), lundi.Month(), lundi.Day(), 0, 0, 0, 0, lundi.Location())
	for lundi.Weekday() != time.Monday {
		lundi = lundi.AddDate(0, 0, -1)
	}
	for _, j := range []int{0, 2} {
		jour := lundi.AddDate(0, 0, j).Format("2006-01-02")
		marie.Get("/menus/" + jour + "/soir")
		marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe"})
	}
	f, err := a.Q.FamilleParID(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	mb, err := a.Q.MembresDeFamille(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	c := a.NouveauContexte(mb[0], f, "", nil)
	if s, err := m.semaine(t.Context(), c, lundi, lundi.AddDate(0, 0, 7)); err != nil || s != "12 repas à prévoir" {
		t.Fatalf("semaine : %q %v", s, err)
	}
	if s, _ := m.semaine(t.Context(), c, lundi, lundi.AddDate(0, 0, 1)); s != "1 repas à prévoir" {
		t.Fatalf("un jour : %q", s)
	}
}
