// SPDX-License-Identifier: GPL-3.0-or-later

package compteurs

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestPrix(t *testing.T) {
	for s, v := range map[string]int64{"": 0, "0,2016": 2016, "4.5": 45000, "12": 120000} {
		if n, ok := lirePrix(s); !ok || n != v {
			t.Errorf("%q : %d %v", s, n, ok)
		}
		if n, _ := lirePrix(ecrirePrix(v)); n != v {
			t.Errorf("aller-retour %d : %q", v, ecrirePrix(v))
		}
	}
	for _, s := range []string{"-1", "a", "0,20161", ",5", "2000"} {
		if _, ok := lirePrix(s); ok {
			t.Errorf("%q accepté", s)
		}
	}
	if c := cout(125, 2016); c != 2520 {
		t.Error(c)
	}
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/compteurs/nouveau")
	marie.Post("/compteurs", map[string]string{"genre": "electricite", "prix": "0,2"})
	auj := essai.Maintenant()
	marie.Post("/compteurs/1/releves", map[string]string{"valeur": "1000", "jour": auj.AddDate(0, 0, -30).Format(formatJour)})
	marie.Post("/compteurs/1/releves", map[string]string{"valeur": "1100", "jour": auj.Format(formatJour)})
	for _, u := range []string{"/compteurs", "/compteurs/1"} {
		if _, p := marie.Get(u); !strings.Contains(p, "20,00") {
			t.Errorf("%s : coût pour un parent", u)
		}
		if _, p := lea.Get(u); strings.Contains(p, "20,00") {
			t.Errorf("%s : pas pour un enfant", u)
		}
	}
}

// Le relevé « compteur neuf » supprimé : pas de consommation négative.
func TestSupprimerCompteurNeuf(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	marie.Get("/compteurs/nouveau")
	marie.Post("/compteurs", map[string]string{"genre": "eau"})
	for i, x := range []map[string]string{{"valeur": "1000"}, {"valeur": "0", "neuf": "1"}, {"valeur": "10"}} {
		x["jour"] = auj.AddDate(0, 0, -60+30*i).Format(formatJour)
		if code, _ := marie.Post("/compteurs/1/releves", x); code != 200 {
			t.Fatal(code)
		}
	}
	marie.Post("/compteurs/1/releves/2/supprimer", nil)
	var neuf int
	if err := a.DB.QueryRow("SELECT neuf FROM compteurs_releves WHERE id = 3").Scan(&neuf); err != nil || neuf != 1 {
		t.Errorf("neuf %d %v", neuf, err)
	}
	if _, p := marie.Get("/compteurs"); strings.Contains(p, "-495") || strings.Contains(p, "−") {
		t.Error("consommation négative")
	}
}
