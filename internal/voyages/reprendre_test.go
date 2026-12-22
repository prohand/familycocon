// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestReprendreValise(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	marie.Get("/voyages/nouveau")
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	creer := func(nom string, membres ...string) {
		if code, _ := marie.PostValeurs("/voyages", url.Values{"nom": {nom}, "emoji": {emojis[0]}, "du": {cle(5)}, "au": {cle(9)}, "voyageur": membres}); code != 200 {
			t.Fatalf("%s : %d", nom, code)
		}
	}
	creer("Mer", "1", "2")
	creer("Montagne", "1")
	marie.Post("/voyages/1/valise", map[string]string{"texte": "Clés\nCarte"})
	marie.Post("/voyages/1/valise", map[string]string{"texte": "Doudou", "membre": "2"})
	marie.Post("/voyages/2/valise", map[string]string{"texte": "clés"})
	if _, p := marie.Get("/voyages/2"); !strings.Contains(p, "Mer (3)") {
		t.Fatal("valise proposée")
	}
	marie.Post("/voyages/2/valise", map[string]string{"reprendre": "1"})
	l, _ := a.Q.ValiseVoyage(t.Context(), 2)
	if len(l) != 2 || l[1].Texte != "Carte" { // pas de doublon, ni le doudou de Léa, qui ne part pas
		t.Errorf("valise : %+v", l)
	}
	if code, _ := marie.Post("/voyages/2/valise", map[string]string{"reprendre": "99"}); code != 404 {
		t.Errorf("voyage inconnu : %d", code)
	}
}

// Une note ajoutée au retour : les absences du voyage fini restent.
func TestVoyageFiniGardeAbsences(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/voyages/nouveau")
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	v := url.Values{"nom": {"Mer"}, "emoji": {emojis[0]}, "du": {cle(0)}, "au": {cle(2)}, "voyageur": {"1"}}
	marie.PostValeurs("/voyages", v)
	for _, s := range []string{"UPDATE voyages SET du = '" + cle(-9) + "', au = '" + cle(-5) + "'", "UPDATE absences SET du = '" + cle(-9) + "', au = '" + cle(-5) + "'"} {
		if _, err := a.DB.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	v.Set("du", cle(-9))
	v.Set("au", cle(-5))
	v.Set("notes", "Très beau")
	if code, _ := marie.PostValeurs("/voyages/1", v); code != 200 {
		t.Fatal(code)
	}
	var n int
	if err := a.DB.QueryRow("SELECT (SELECT count(*) FROM absences) + (SELECT count(*) FROM voyages WHERE notes <> '')").Scan(&n); err != nil || n != 2 {
		t.Errorf("%d %v", n, err)
	}
}
