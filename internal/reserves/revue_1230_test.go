// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

// Le nombre baissé dans le formulaire : comme le bouton « − ».
func TestRevueSeuilParFormulaire(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "6", "seuil": "2"})
	c, _ := marie.Post("/reserves/1", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "1", "seuil": "2"})
	var n, nb int
	_ = a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n)
	_ = a.DB.QueryRow(`SELECT nombre FROM reserves WHERE id = 1`).Scan(&nb)
	if n != 1 {
		t.Errorf("code %d, nombre %d, seuil 2 : %d produit aux courses, attendu 1", c, nb, n)
	}
	// Déjà dessous, ou nombre pas changé : rien de plus.
	_, _ = a.DB.Exec(`DELETE FROM produits`)
	marie.Post("/reserves/1", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "1", "seuil": "2"})
	marie.Post("/reserves", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "5"})
	marie.Post("/reserves/2", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "5", "seuil": "5"})
	marie.Post("/reserves/2", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "6", "seuil": "5"})
	if _ = a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); n != 0 {
		t.Errorf("rien de moins : %d produit aux courses", n)
	}
}

// Stock déjà sous le nombre choisi : « Fini » ajoute aux courses.
func TestRevueFiniSousLeSeuil(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "1", "seuil": "2"})
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "1", "seuil": "2"})
	var l, n int
	a.DB.QueryRow(`SELECT count(*) FROM reserves`).Scan(&l)
	marie.Post("/reserves/1/fini", nil)
	a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n)
	if n != 1 {
		t.Errorf("%d lots, seuil 2, un fini : il en reste 1, aux courses : %d", l, n)
	}
}
