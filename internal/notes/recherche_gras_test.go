// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un mot en gras au milieu d'une phrase n'empêche pas de la trouver.
func TestRechercheNoteMotEnGras(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Vacances", "texte": "Prendre la **clé rouge** du garage\nCode ++de la++ porte", "visibilite": "famille"})
	for _, q := range []string{"clé rouge", "la clé", "rouge du garage", "code de la porte"} {
		if _, p := marie.Get("/notes?q=" + strings.ReplaceAll(q, " ", "+")); !strings.Contains(p, "Vacances") {
			t.Errorf("« %s » ne trouve pas la note", q)
		}
	}
}
