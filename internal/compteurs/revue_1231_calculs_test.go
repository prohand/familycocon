// SPDX-License-Identifier: GPL-3.0-or-later

package compteurs

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Le compteur neuf est relevé une première fois, puis on retrouve la fiche
// du remplacement et on note après coup son chiffre de départ : ce qui a été
// consommé entre les deux compte.
func TestDepartDuCompteurNeufNoteApresCoup(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/compteurs", map[string]string{"nom": "Eau", "genre": "eau", "unite": "m³"})
	for _, x := range []map[string]string{
		{"valeur": "500", "jour": "2025-01-01"},
		{"valeur": "20", "jour": "2025-03-01", "neuf": "1"}, // premier chiffre vu sur le neuf
		{"valeur": "0", "jour": "2025-02-10", "neuf": "1"},  // la fiche du remplacement
	} {
		if code, corps := marie.Post("/compteurs/1/releves", x); code != 200 {
			t.Fatalf("%v : %d %s", x, code, corps)
		}
	}
	_, page := marie.Get("/compteurs/1")
	if !strings.Contains(page, "&#43; 20 m³ en 19 jours") {
		t.Error("les 20 m³ du compteur neuf (du 10/02 au 01/03) ne sont pas comptés")
	}
	// Le relevé d'avant reste celui de l'ancien compteur : pas de période
	// entre 500 et 0.
	if strings.Contains(page, "&#43; -") {
		t.Error("consommation négative au remplacement")
	}
}
