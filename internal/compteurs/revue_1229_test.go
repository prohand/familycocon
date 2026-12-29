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

// Compteur changé dans la journée : l'ancien et le neuf, notés le même jour,
// restent tous les deux, et l'ancien garde sa consommation.
func TestCompteurChangeLeJourMeme(t *testing.T) {
	for nom, neufDAbord := range map[string]bool{"ancien d'abord": false, "neuf d'abord": true} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		marie.Post("/compteurs", map[string]string{"genre": "eau"})
		noter := func(j int, v, neuf string) (int, string) {
			return marie.Post("/compteurs/1/releves", map[string]string{"valeur": v, "jour": essai.Maintenant().AddDate(0, 0, j).Format(formatJour), "neuf": neuf})
		}
		noter(-60, "100", "")
		if neufDAbord {
			noter(-30, "2", "1")
			noter(-30, "112", "")
		} else {
			noter(-30, "112", "")
			noter(-30, "2", "1")
		}
		if code, _ := noter(-30, "90", ""); code != 400 {
			t.Errorf("%s : l'ancien recule : %d", nom, code)
		}
		if code, _ := noter(-30, "3", "1"); code != 200 { // corrigé
			t.Errorf("%s : neuf corrigé : %d", nom, code)
		}
		_, p := noter(0, "10", "")
		for _, x := range []string{"112 m³", "&#43; 12 m³ en 30 jours", "&#43; 7 m³ en 30 jours"} {
			if strings.Count(p, x) != 1 {
				t.Errorf("%s : %q vu %d fois", nom, x, strings.Count(p, x))
			}
		}
		l, err := a.Q.RelevesFamille(t.Context(), 1)
		if err != nil || len(l) != 4 || l[1].Neuf != 0 || l[2].Neuf != 1 || l[2].Valeur != 3000 {
			t.Errorf("%s : %v %+v", nom, err, l)
		}
	}
}
