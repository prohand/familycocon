// SPDX-License-Identifier: GPL-3.0-or-later

package fetes

import (
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Une fête supprimée : « Tom vient » n'ouvre pas la fête suivante, qui
// reprend son numéro.
func TestFeteSupprimeeNouvelle(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 10).Format(formatJour)
	marie.Get("/fetes/nouvelle")
	marie.Post("/fetes", map[string]string{"titre": "Les 8 ans de Léa", "jour": jour})
	marie.Post("/fetes/1/lien", map[string]string{"ouvrir": "1"})
	f, err := a.Q.FeteParID(t.Context(), donnees.FeteParIDParams{ID: 1, FamilleID: 1})
	if err != nil {
		t.Fatal(err)
	}
	invite := essai.NouveauNavigateur(t, srv)
	invite.Get("/fete/" + f.Jeton)
	invite.Post("/fete/"+f.Jeton, map[string]string{"nom": "Tom", "reponse": "1"})
	marie.Get("/fetes/1")
	marie.Post("/fetes/1/supprimer", nil)
	marie.Post("/fetes", map[string]string{"titre": "Crémaillère", "jour": jour})
	_, p := marie.Get("/activite")
	if !strings.Contains(p, "Tom") {
		t.Fatal("nouvelle absente")
	}
	if strings.Contains(p, `href="/fetes/1"`) {
		t.Error("la réponse de Tom à « Les 8 ans de Léa » ouvre « Crémaillère »")
	}
}
