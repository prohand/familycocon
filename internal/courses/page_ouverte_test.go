// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"testing"

	"familycocon/internal/essai"
)

// Marie note le prix du lait pendant que Paul en ajoute deux, puis le met sur
// une autre liste : elle n'enlève ni l'un ni l'autre.
func TestPageOuverteGardeLaQuantite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/courses")
	paul.Get("/courses")
	marie.Post("/courses/listes", map[string]string{"nom": "Drive"})
	marie.Post("/courses/liste/1/produits", map[string]string{"produit": "2 laits"})
	marie.Htmx = true
	_, form := marie.Get("/courses/produit/1/modifier")
	v := essai.Formulaire(t, form, "/courses/produit/1")
	paul.Post("/courses/liste/1/produits", map[string]string{"produit": "2 laits"})
	paul.Post("/courses/produit/1", map[string]string{"nom": "Laits", "quantite": "4", "rayon": v.Get("rayon"), "liste": "2"})
	v.Set("prix", "1,20")
	if code, p := marie.PostValeurs("/courses/produit/1", v); code != 200 {
		t.Fatal(code, p)
	}
	var quantite string
	var liste, prix int64
	if err := a.DB.QueryRow("SELECT quantite, liste_id, prix FROM produits").Scan(&quantite, &liste, &prix); err != nil {
		t.Fatal(err)
	}
	if quantite != "4" || liste != 2 || prix != 120 {
		t.Errorf("quantité %q sur la liste %d (prix %d), attendu 4 sur la liste 2 (120)", quantite, liste, prix)
	}
	// Changées exprès : prises.
	_, form = marie.Get("/courses/produit/1/modifier")
	v = essai.Formulaire(t, form, "/courses/produit/1")
	v.Set("quantite", "1")
	v.Set("liste", "1")
	marie.PostValeurs("/courses/produit/1", v)
	if _ = a.DB.QueryRow("SELECT quantite, liste_id FROM produits").Scan(&quantite, &liste); quantite != "1" || liste != 1 {
		t.Errorf("changement voulu non pris : %q, liste %d", quantite, liste)
	}
}
