// SPDX-License-Identifier: GPL-3.0-or-later

package sondages

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// L'avis « Tout le monde a voté » part au premier choix du dernier votant : à
// plusieurs réponses, il ne dit pas qui gagne.
func TestRevueAvisPlusieurs(t *testing.T) {
	for _, plusieurs := range []string{"", "1"} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		lea := essai.Enfant(t, srv, marie, "Léa")
		marie.Post("/sondages", map[string]string{"question": "Samedi ?", "choix": "Pizza\nCrêpes\nSoupe", "plusieurs": plusieurs})
		marie.Post("/sondages/1/voter", map[string]string{"choix": "1"})
		lea.Post("/sondages/1/voter", map[string]string{"choix": "1"})
		var s string
		if err := a.DB.QueryRow("SELECT texte FROM journal WHERE texte LIKE 'Tout le monde%'").Scan(&s); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(s, "Pizza") != (plusieurs == "") {
			t.Errorf("plusieurs %q : %s", plusieurs, s)
		}
	}
}
