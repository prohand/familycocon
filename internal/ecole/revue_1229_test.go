// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Coché longtemps après la date : montré avec les faits, à décocher si besoin.
func TestVieuxCochesMontres(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	demain, vieux := repetition.CleJour(auj.AddDate(0, 0, 1)), repetition.CleJour(auj.AddDate(0, 0, -20))
	marie.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "Assurance scolaire", "jour": demain})
	marie.Post("/ecole/devoirs", map[string]string{"enfant": "2", "texte": "Poésie du hibou", "jour": demain})
	voir := func(moment string, veut bool) {
		t.Helper()
		for adr, x := range map[string]string{"/ecole/papiers?enfant=2": "Assurance scolaire", "/ecole/devoirs?enfant=2": "Poésie du hibou"} {
			if _, p := marie.Get(adr); strings.Contains(p, x) != veut {
				t.Errorf("%s : %s, attendu %v", moment, x, veut)
			}
		}
	}
	regler := func(champ string, fait int64) {
		t.Helper()
		for _, x := range []string{"UPDATE ecole_papiers SET jour = ?, rendu_le = ?", "UPDATE ecole_devoirs SET jour = ?, fait_le = ?"} {
			if _, err := a.DB.Exec(x, champ, fait); err != nil {
				t.Fatal(err)
			}
		}
	}
	regler(vieux, 0)
	voir("en retard", true)
	regler(vieux, auj.Unix())
	voir("coché à l'instant", true)
	regler(vieux, auj.AddDate(0, 0, -19).Unix())
	voir("coché il y a longtemps", false)
}
