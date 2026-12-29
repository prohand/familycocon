// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"fmt"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

// 6 laits ; un ouvert, puis « Fini » : il en reste 5, rien à racheter.
func TestRevueFiniResteDautres(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "6", "seuil": "2"})
	marie.Post("/reserves/1/ouvrir", map[string]string{"jours": "3"})
	marie.Post("/reserves/2/fini", nil)
	l, _ := a.Q.ReservesFamille(t.Context(), 1)
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); err != nil || n != 0 {
		t.Errorf("aux courses : %d %v ; en reserve %+v", n, err, l)
	}
	dernier := func(nom string) string {
		var id int64
		if err := a.DB.QueryRow(`SELECT max(id) FROM reserves WHERE nom = ?`, nom).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/reserves/%d/fini", id)
	}
	// « Fini, à racheter » (menu « ⋯ ») : demandé, donc ajouté.
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "1"})
	marie.Post(dernier("Lait"), map[string]string{"racheter": "1"})
	if _ = a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); n != 1 {
		t.Errorf("à racheter : %d", n)
	}
	// Le dernier lot : ajouté d'office, comme avant.
	marie.Post("/reserves", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "1"})
	marie.Post(dernier("Riz"), nil)
	if _ = a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); n != 2 {
		t.Errorf("dernier lot : %d", n)
	}
}
