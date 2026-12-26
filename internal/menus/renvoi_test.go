// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/reserves"
)

// jourAVenir : un jour futur (les repas passés ne partent plus aux courses).
func jourAVenir() string { return time.Now().AddDate(0, 0, 2).Format("2006-01-02") }

// Repas modifié après un envoi aux courses : seule la ligne nouvelle part ;
// les quantités déjà sur la liste ne doublent pas et un produit pris le reste.
func TestRenvoiApresModification(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/menus/" + jour + "/soir")
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "2 oignons\nCarottes"})
	marie.Htmx = true
	if code, _ := marie.Post("/menus/"+jour+"/soir/courses", nil); code != 200 {
		t.Fatalf("premier envoi : %d", code)
	}
	marie.Htmx = false
	// Les carottes sont prises au magasin.
	if _, err := a.DB.Exec(`UPDATE produits SET pris = 1 WHERE nom = 'Carottes'`); err != nil {
		t.Fatal(err)
	}
	// Un ingrédient de plus : la page ne propose que lui.
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "2 oignons\nCarottes\nPoireaux"})
	if _, page := marie.Get("/menus/" + jour + "/soir"); !strings.Contains(page, `name="ingr" value="Poireaux"`) || strings.Contains(page, `name="ingr" value="2 oignons"`) {
		t.Fatalf("ingrédients proposés au renvoi :\n%s", page)
	}
	marie.PostValeurs("/menus/"+jour+"/soir/courses", url.Values{"choix": {"1"}, "ingr": {"Poireaux"}})
	var qte string
	var pris int
	if err := a.DB.QueryRow(`SELECT quantite FROM produits WHERE nom = 'Oignons'`).Scan(&qte); err != nil || qte != "2" {
		t.Fatalf("oignons : %q (attendu 2) %v", qte, err)
	}
	if err := a.DB.QueryRow(`SELECT pris FROM produits WHERE nom = 'Carottes'`).Scan(&pris); err != nil || pris != 1 {
		t.Fatalf("carottes redevenues à prendre : %d %v", pris, err)
	}
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits WHERE nom = 'Poireaux'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("poireaux : %d %v", n, err)
	}
	// Même chose par le bouton « semaine » (tous les ingrédients).
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "2 oignons\nCarottes\nPoireaux\nSel"})
	marie.Post("/menus/semaine/courses", map[string]string{"date": jour})
	if err := a.DB.QueryRow(`SELECT quantite FROM produits WHERE nom = 'Oignons'`).Scan(&qte); err != nil || qte != "2" {
		t.Fatalf("oignons après la semaine : %q %v", qte, err)
	}
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("produits : %d (attendu 4) %v", n, err)
	}
}

// Liste de courses pleine : un message, et le repas peut être renvoyé
// (il n'est pas marqué « aux courses », aucun ingrédient perdu en silence).
func TestListePleine(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/courses")
	var liste int64
	if err := a.DB.QueryRow(`SELECT id FROM listes`).Scan(&liste); err != nil {
		t.Fatal(err)
	}
	// 2000 produits (le plafond d'une liste).
	if _, err := a.DB.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000)
		INSERT INTO produits (liste_id, nom, quantite, rayon, emoji, cree_le) SELECT ?, 'P' || i, '', 'autre', '🛍️', 0 FROM n`, liste); err != nil {
		t.Fatal(err)
	}
	jour := jourAVenir()
	marie.Get("/menus/" + jour + "/soir")
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Soupe", "ingredients": "Poireaux"})
	code, page := marie.Post("/menus/"+jour+"/soir/courses", nil)
	if code != http.StatusBadRequest || !strings.Contains(page, "pleine") {
		t.Fatalf("liste pleine : %d", code)
	}
	var dans int
	if err := a.DB.QueryRow(`SELECT dans_courses FROM repas`).Scan(&dans); err != nil || dans != 0 {
		t.Fatalf("repas marqué aux courses malgré la liste pleine : %d %v", dans, err)
	}
	if code, _ := marie.Post("/menus/semaine/courses", map[string]string{"date": jour}); code != http.StatusBadRequest {
		t.Fatalf("semaine, liste pleine : %d", code)
	}
}

// Un autre plat à la place (nom et ingrédients changés) : ses ingrédients
// sont proposés, même ceux que l'ancien plat avait déjà envoyés.
func TestAutrePlatApresEnvoi(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/menus/" + jour + "/soir")
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Pâtes bolo", "ingredients": "Pâtes\nTomates"})
	marie.Htmx = true
	if code, _ := marie.Post("/menus/"+jour+"/soir/courses", nil); code != 200 {
		t.Fatalf("premier envoi : %d", code)
	}
	marie.Htmx = false
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Ratatouille", "ingredients": "Courgettes\nTomates"})
	if _, page := marie.Get("/menus/" + jour + "/soir"); !strings.Contains(page, `name="ingr" value="Tomates"`) {
		t.Fatalf("tomates de la ratatouille non proposées :\n%s", page)
	}
}

func TestResteAEnvoyer(t *testing.T) {
	for _, x := range []struct{ choisis, repas, envoyes, veut string }{
		{"1,5 kg de farine", "1,5 kg de farine", "1 kg de farine", "0,5 kg Farine"},
		{"1 kg de farine", "1 kg de farine", "500 g de farine", "500 g Farine"},
		{"120 g de beurre", "120 g de beurre", "100 g de beurre\n50 g de beurre", ""},
		{"180 g de beurre", "180 g de beurre", "100 g de beurre\n50 g de beurre", "30 g Beurre"},
		{"80 g de beurre", "100 g de beurre\n80 g de beurre", "100 g de beurre\n50 g de beurre", "30 g Beurre"},
		{"20 g de beurre", "100 g de beurre\n20 g de beurre\n30 g de beurre", "100 g de beurre", "20 g Beurre"},
		{"1 kg d'œufs", "1 kg d'œufs", "2 œufs", "1 kg d'œufs"},
		{"100 g de sel\n50 g de sel", "100 g de sel\n50 g de sel", "", "100 g de sel|50 g de sel"},
	} {
		if v := strings.Join(resteAEnvoyer(lignes(x.choisis), x.repas, x.envoyes), "|"); v != x.veut {
			t.Errorf("%q après %q : %q, attendu %q", x.repas, x.envoyes, v, x.veut)
		}
	}
}

// Envoi d'un geste (la semaine, ou un repas) : ce qui est en réserve reste à
// la maison, et le message le dit.
func TestEnvoiSaufReserves(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { brancher(a); reserves.Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := jourAVenir()
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Lasagnes", "lieu": "congelateur", "nombre": "2"})
	marie.Post("/menus/"+jour+"/midi", map[string]string{"nom": "Lasagnes", "ingredients": "2 lasagnes\nSalade"})
	marie.Post("/menus/"+jour+"/soir", map[string]string{"nom": "Gratin", "ingredients": "Lasagnes\nCrème"})
	_, p := marie.Post("/menus/"+jour+"/midi/courses", nil)
	if !strings.Contains(p, "1 ingrédient ajouté aux courses 🛒 1 laissé, déjà en réserve : Lasagnes") {
		t.Errorf("message du repas :\n%s", p)
	}
	_, p = marie.Post("/menus/semaine/courses", map[string]string{"date": jour})
	if !strings.Contains(p, "1 laissé, déjà en réserve : Lasagnes") {
		t.Errorf("message de la semaine :\n%s", p)
	}
	var noms string
	if err := a.DB.QueryRow(`SELECT group_concat(nom) FROM (SELECT nom FROM produits ORDER BY nom)`).Scan(&noms); err != nil || noms != "Crème,Salade" {
		t.Fatalf("aux courses : %q %v", noms, err)
	}
	// Un même nom n'est dit qu'une fois.
	if s := bilanCourses(0, strings.Split(strings.Repeat("a ", 20)+"b", " ")); !strings.HasSuffix(s, "2 laissés, déjà en réserve : a, b") {
		t.Errorf("doublons : %q", s)
	}
}
