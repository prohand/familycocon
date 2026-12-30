// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Résumé du soir : un papier à rendre demain n'est dit qu'une fois, aux
// parents comme à l'enfant.
func TestRevuePapierUneFoisLeSoir(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	demain := time.Date(auj.Year(), auj.Month(), auj.Day()+1, 0, 0, 0, 0, auj.Location())
	if _, err := a.DB.Exec("INSERT INTO ecole_papiers (famille_id, membre_id, quoi, jour, cree_le) VALUES (1, 2, 'Fiche cantine', ?, 1)", repetition.CleJour(demain)); err != nil {
		t.Fatal(err)
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	mb, _ := a.Q.MembresDeFamille(t.Context(), 1)
	for _, x := range mb {
		s := a.TexteSoir(t.Context(), a.NouveauContexte(x, f, "", nil), demain, a.Echeances(t.Context(), f, demain, demain.AddDate(0, 0, 1)))
		if n := strings.Count(s, "Fiche cantine"); n != 1 {
			t.Errorf("%s : %d fois\n%s", x.Nom, n, s)
		}
	}
}
