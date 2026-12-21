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
