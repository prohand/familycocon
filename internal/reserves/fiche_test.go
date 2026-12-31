// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Fiche ouverte pendant qu'un autre prend deux briques : enregistrer le détail
// ne remet pas l'ancien nombre.
func TestFicheOuverteGardeLeNombre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	nombre := func(attendu int) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow("SELECT nombre FROM reserves WHERE id = 1").Scan(&n); err != nil || n != attendu {
			t.Errorf("nombre = %d (%v), attendu %d", n, err, attendu)
		}
	}
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "6"})
	if _, page := marie.Get("/reserves/1"); !strings.Contains(page, `name="nombre_avant" value="6"`) {
		t.Error("la fiche n'envoie pas le nombre affiché")
	}
	for range 2 {
		paul.Post("/reserves/1/nombre", map[string]string{"sens": "moins"})
	}
	marie.Post("/reserves/1", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "6", "nombre_avant": "6", "detail": "demi-écrémé"})
	nombre(4)
	// Nombre changé exprès : il est pris.
	marie.Post("/reserves/1", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "3", "nombre_avant": "4"})
	nombre(3)
}
