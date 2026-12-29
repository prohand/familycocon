// SPDX-License-Identifier: GPL-3.0-or-later

package compteurs

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Compteur remplacé : l'alerte de l'ancien n'est pas redonnée.
func TestPasDAlerteCompteurNeuf(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	marie.Post("/compteurs", map[string]string{"genre": "eau"})
	noter := func(jour int, v, neuf string) string {
		t.Helper()
		code, p := marie.Post("/compteurs/1/releves", map[string]string{"valeur": v, "jour": auj.AddDate(0, 0, jour).Format(formatJour), "neuf": neuf})
		if code != 200 {
			t.Fatalf("%d %s", code, p)
		}
		return p
	}
	noter(-120, "100", "")
	noter(-90, "110", "")
	noter(-60, "120", "")
	if p := noter(-30, "150", ""); !strings.Contains(p, "de plus que") {
		t.Fatal("pas d'alerte pour la fuite")
	}
	if p := noter(-1, "0", "1"); strings.Contains(p, "de plus que") {
		t.Error("alerte redonnée au compteur neuf")
	}
}
