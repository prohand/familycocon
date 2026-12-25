// SPDX-License-Identifier: GPL-3.0-or-later

package compteurs

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestValeurs(t *testing.T) {
	for s, v := range map[string]int64{"1234,5": 1234500, "1 234.567": 1234567, "0": 0, "12": 12000} {
		if n, ok := lireValeur(s); !ok || n != v {
			t.Errorf("%q : %d %v", s, n, ok)
		}
	}
	for _, s := range []string{"", "-3", "abc", "1,2,3", "1,2345", "12345678901", ",5"} {
		if n, ok := lireValeur(s); ok {
			t.Errorf("%q accepté : %d", s, n)
		}
	}
	for v, s := range map[int64]string{1234567: "1234,567", 1234500: "1234,5", 1234000: "1234", 50: "0,05"} {
		if x := ecrireValeur(v); x != s {
			t.Errorf("%d : %q", v, x)
		}
	}
	for v, s := range map[float64]string{0.421: "0,42", 12.5: "12,5", 340.4: "340", 200: "200", 10: "10"} {
		if x := ecrireVolume(v); x != s {
			t.Errorf("%v : %q", v, x)
		}
	}
}

// serie : un relevé tous les 30 jours, avec ces consommations.
func serie(debut string, volumes ...int64) []donnees.CompteurReleve {
	j, v := jourDe(debut), int64(100_000)
	l := []donnees.CompteurReleve{{Jour: debut, Valeur: v}}
	for _, x := range volumes {
		j, v = j.AddDate(0, 0, 30), v+x*1000
		l = append(l, donnees.CompteurReleve{Jour: j.Format(formatJour), Valeur: v})
	}
	return l
}

func TestHausse(t *testing.T) {
	for nom, x := range map[string]struct {
		l       []donnees.CompteurReleve
		p       int
		anPasse bool
	}{
		"régulier":         {serie("2026-01-01", 10, 10, 10), 0, false},
		"fuite":            {serie("2026-01-01", 10, 10, 10, 18), 80, false},
		"juste en dessous": {serie("2026-01-01", 10, 10, 10, 14), 0, false},
		"trop peu connu":   {serie("2026-01-01", 10, 30), 0, false},
		// 14 mois : l'hiver dernier était aussi haut, rien d'anormal.
		"chaque hiver": {serie("2024-12-01", 40, 40, 40, 20, 5, 5, 5, 5, 5, 5, 10, 20, 40, 41), 0, false},
		// Le même mois l'an dernier : deux fois moins.
		"pire que l'an dernier": {serie("2024-12-01", 20, 20, 20, 20, 20, 20, 20, 20, 20, 20, 20, 20, 20, 40), 100, true},
	} {
		if p, an := hausse(periodes(x.l)); p != x.p || an != x.anPasse {
			t.Errorf("%s : %d %v", nom, p, an)
		}
	}
	// Compteur remplacé : la chute n'est pas une période.
	l := serie("2026-01-01", 10, 10)
	l = append(l, donnees.CompteurReleve{Jour: "2026-05-01", Valeur: 0, Neuf: 1}, donnees.CompteurReleve{Jour: "2026-05-31", Valeur: 9000})
	if p := periodes(l); len(p) != 3 || p[2].Volume != 9 {
		t.Errorf("compteur neuf : %+v", p)
	}
}

func TestCompteurs(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/compteurs/nouveau")
	lea.Get("/compteurs")
	if code, _ := lea.Post("/compteurs", map[string]string{"genre": "eau"}); code != http.StatusForbidden {
		t.Errorf("Léa crée un compteur : %d", code)
	}
	if code, p := marie.Post("/compteurs", map[string]string{"genre": "eau"}); code != 200 || !strings.Contains(p, "💧 Eau") {
		t.Fatalf("créer : %d", code)
	}
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	noter := func(jour int, v, neuf string) (int, string) {
		return lea.Post("/compteurs/1/releves", map[string]string{"valeur": v, "jour": cle(jour), "neuf": neuf})
	}
	for _, x := range []struct {
		jour int
		v    string
	}{{-125, "100"}, {-95, "110"}, {-65, "120"}, {-35, "130"}} {
		if code, _ := noter(x.jour, x.v, ""); code != 200 {
			t.Fatalf("relevé %v : %d", x, code)
		}
	}
	if code, p := noter(-1, "120", ""); code != 400 || !strings.Contains(p, "moins que le relevé d") {
		t.Errorf("compteur qui recule : %d", code)
	}
	if code, _ := noter(-50, "140", ""); code != 400 {
		t.Errorf("plus que le relevé d'après : %d", code)
	}
	if code, _ := noter(2, "150", ""); code != 400 {
		t.Errorf("dans le futur : %d", code)
	}
	f, err := a.Q.FamilleParID(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	if _, p := marie.Get("/compteurs"); !strings.Contains(p, "Relevé à faire") {
		t.Error("35 jours après : à relever")
	}
	if code, p := noter(-1, "160", ""); code != 200 || !strings.Contains(p, "% de plus que") || !strings.Contains(p, "Une fuite") || !strings.Contains(p, "<svg") {
		t.Fatalf("fuite : %d", code)
	}
	if l, err := m.echeances(t.Context(), f, debut, debut.AddDate(0, 0, 40)); err != nil || len(l) != 1 || !l[0].Parents {
		t.Errorf("prochain relevé : %v %v", l, err)
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "Consommation en hausse") {
		t.Error("tuile")
	}
	if code, _ := noter(0, "3", "1"); code != 200 {
		t.Errorf("compteur remplacé : %d", code)
	}
	if code, _ := lea.Post("/compteurs/1/releves/1/supprimer", nil); code != http.StatusForbidden {
		t.Errorf("Léa supprime un relevé : %d", code)
	}
	marie.Post("/compteurs/1", map[string]string{"nom": "Eau du jardin", "unite": "L"})
	if _, p := marie.Post("/compteurs/1/releves/1/supprimer", nil); !strings.Contains(p, "Eau du jardin") || !strings.Contains(p, "compteur neuf") {
		t.Error("fiche modifiée")
	}
	marie.Post("/compteurs/1/supprimer", nil)
	if code, _ := marie.Get("/compteurs/1"); code != 404 {
		t.Errorf("supprimé : %d", code)
	}
}

// Double envoi : un seul compteur, et sa page dans les deux cas.
func TestCompteurDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/compteurs/nouveau")
	for i := range 2 {
		if code, p := marie.Post("/compteurs", map[string]string{"genre": "eau"}); code != 200 || !strings.Contains(p, "/compteurs/1/releves") {
			t.Errorf("envoi %d : %d", i+1, code)
		}
	}
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM compteurs").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d compteurs (%v)", n, err)
	}
}
