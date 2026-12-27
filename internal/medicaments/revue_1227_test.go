// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// contexteTest : Marie, dans ce fuseau.
func contexteTest(t *testing.T, a *appli.App, fuseau string) *appli.Contexte {
	t.Helper()
	if _, err := a.DB.Exec("UPDATE familles SET fuseau = ?", fuseau); err != nil {
		t.Fatal(err)
	}
	mb, err := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: 1, FamilleID: 1})
	if err != nil {
		t.Fatal(err)
	}
	f, err := a.Q.FamilleParID(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return a.NouveauContexte(mb, f, "", nil)
}

// fuseauA : un fuseau où il est cette heure-là maintenant.
func fuseauA(heure int) string {
	d := ((heure-time.Now().UTC().Hour())%24 + 24) % 24
	if d > 12 {
		return fmt.Sprintf("Etc/GMT+%d", 24-d)
	}
	return fmt.Sprintf("Etc/GMT-%d", d)
}

// La baby-sitter regarde sa page après minuit : les prises de la soirée y
// sont encore, déjà données ou non.
func TestProgrammeApresMinuit(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	m := &Module{a: a}
	c := contexteTest(t, a, fuseauA(0))
	veille := repetition.CleJour(c.Maintenant().AddDate(0, 0, -1))
	if _, err := a.DB.Exec("INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, tous_les, du, stock, cree_le) VALUES (1, 1, 2, 'Sirop', '20:00,23:30', 1, ?, -1, 1)", veille); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("INSERT INTO medicaments_prises (medicament_id, jour, heure, pris_le) VALUES (1, ?, '20:00', 1)", veille); err != nil {
		t.Fatal(err)
	}
	lire := func(c *appli.Contexte) string {
		l, err := m.programme(t.Context(), c, c.Maintenant(), c.Maintenant().Add(6*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, x := range l {
			s = append(s, fmt.Sprint(x.Quand.Format("2006-01-02 15:04"), " ", x.Fait))
		}
		return strings.Join(s, ", ")
	}
	if s := lire(c); s != veille+" 20:00 true, "+veille+" 23:30 false" {
		t.Errorf("après minuit : %q", s)
	}
	// Le matin, la veille n'y est plus.
	if s := lire(contexteTest(t, a, fuseauA(9))); s != "" {
		t.Errorf("le matin : %q", s)
	}
}

// Une prise cochée à une heure retirée depuis du traitement : l'échéance
// « Racheter » compte comme la page.
func TestRacheterCommeLaPage(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	m := &Module{a: a}
	c := contexteTest(t, a, "Europe/Paris")
	auj := repetition.CleJour(c.Maintenant())
	if _, err := a.DB.Exec("INSERT INTO medicaments (id, famille_id, membre_id, nom, heures, tous_les, du, stock, cree_le) VALUES (1, 1, 1, 'Sirop', '09:00', 1, ?, 5, 1)", auj); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("INSERT INTO medicaments_prises (medicament_id, jour, heure, pris_le) VALUES (1, ?, '08:00', 1)", auj); err != nil {
		t.Fatal(err)
	}
	v, err := m.vue(t.Context(), c)
	if err != nil || len(v.Lignes) != 1 || !v.Lignes[0].Bas {
		t.Fatalf("la page doit dire « à racheter » : %+v %v", v, err)
	}
	debut, _ := time.ParseInLocation(formatJour, auj, c.Lieu)
	l, err := m.echeances(t.Context(), c.Famille, debut, debut.AddDate(0, 0, 10))
	if err != nil || len(l) != 1 || repetition.CleJour(l[0].Jour) != auj {
		t.Errorf("échéance : %+v %v", l, err)
	}
}
