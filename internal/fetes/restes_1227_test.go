// SPDX-License-Identifier: GPL-3.0-or-later

package fetes

import (
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// La réponse d'un invité est dans « Ce qui s'est passé », pour les parents
// seulement (comme la notification).
func TestReponseDansLActivite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/fetes/nouvelle")
	marie.Post("/fetes", map[string]string{"titre": "8 ans", "jour": essai.Maintenant().AddDate(0, 0, 10).Format(formatJour)})
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	f, _ := a.Q.FeteParID(t.Context(), donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	inv := essai.NouveauNavigateur(t, srv)
	inv.Get("/fete/" + f.Jeton)
	inv.Post("/fete/"+f.Jeton, map[string]string{"nom": "Zoé", "reponse": "1"})
	if code, p := marie.Get("/activite"); code != 200 || !strings.Contains(p, "Zoé vient à « 8 ans »") || !strings.Contains(p, `href="/fetes/1"`) {
		t.Errorf("réponse absente de l'activité (%d) :\n%s", code, p)
	}
	if _, p := lea.Get("/activite"); strings.Contains(p, "Zoé") {
		t.Error("montrée à un enfant")
	}
}
