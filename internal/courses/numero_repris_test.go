// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"testing"

	"familycocon/internal/essai"
)

// Marie corrige le lait ; pendant ce temps, Paul le retire et ajoute du savon,
// qui reprend son numéro : le savon ne devient pas du lait.
func TestEditionNumeroRepris(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/courses")
	paul.Get("/courses")
	marie.Post("/courses/liste/1/produits", map[string]string{"produit": "Lait"})
	if _, err := a.DB.Exec("UPDATE produits SET cree_le = cree_le - 60"); err != nil {
		t.Fatal(err)
	}
	marie.Htmx = true
	_, form := marie.Get("/courses/produit/1/modifier")
	paul.Post("/courses/produit/1/supprimer", nil)
	paul.Post("/courses/liste/1/produits", map[string]string{"produit": "Savon"})
	v := essai.Formulaire(t, form, "/courses/produit/1")
	v.Set("prix", "1,20")
	code, _ := marie.PostValeurs("/courses/produit/1", v)
	var id int64
	var nom string
	if err := a.DB.QueryRow("SELECT id, nom FROM produits").Scan(&id, &nom); err != nil || id != 1 || nom != "Savon" {
		t.Errorf("produit %d : %q (%v), attendu « Savon » (réponse %d)", id, nom, err, code)
	}
}
