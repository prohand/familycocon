// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Rappel « Dans 15 min » qui part plus tard (box coupée) : le temps restant est
// recalculé ; plus rien si l'événement est supprimé, déplacé ou annulé.
func TestRappelAvantRelu(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	m := &Module{a: a}
	d := minuit(essai.Maintenant()).AddDate(0, 0, 3)
	debut := time.Date(d.Year(), d.Month(), d.Day(), 10, 30, 0, 0, d.Location())
	jour := d.Format("2006-01-02")
	un := func(titre, repetition string) envoiAvant {
		t.Helper()
		marie.Get("/agenda/nouveau")
		marie.Post("/agenda", map[string]string{"titre": titre, "date": jour, "heure_debut": "10:30", "repetition": repetition, "rappel_avant": "15min"})
		l := m.rappelsAvantDus(t.Context(), debut.Add(-15*time.Minute))
		if len(l) != 1 || !strings.Contains(l[0].texte, "Dans 15 min : "+titre) {
			t.Fatalf("%s : %+v", titre, l)
		}
		return l[0]
	}
	faire := func(s string, x ...any) {
		t.Helper()
		if _, err := a.DB.Exec(s, x...); err != nil {
			t.Fatal(err)
		}
	}
	relu := func(e envoiAvant, pour int64) string {
		return m.relireAvant(t.Context(), e, pour, debut.Add(-9*time.Minute))
	}

	e := un("Judo", "")
	if s := relu(e, 0); !strings.Contains(s, "Dans 9 min : Judo") {
		t.Errorf("6 minutes plus tard : %q", s)
	}
	faire("UPDATE evenements SET conducteur_id = 1 WHERE id = ?", e.evt)
	if s := relu(e, 1); !strings.Contains(s, "C'est toi qui emmènes · Dans 9 min") {
		t.Errorf("conducteur : %q", s)
	}
	faire("UPDATE evenements SET conducteur_id = NULL WHERE id = ?", e.evt)
	if s := relu(e, 1); s != "" {
		t.Errorf("n'emmène plus : %q", s)
	}
	faire("UPDATE evenements SET debut = debut + 3600, fin = fin + 3600 WHERE id = ?", e.evt)
	if s := relu(e, 0); s != "" {
		t.Errorf("déplacé : %q", s)
	}
	faire("DELETE FROM evenements WHERE id = ?", e.evt)
	if s := relu(e, 0); s != "" {
		t.Errorf("supprimé : %q", s)
	}
	e = un("Piano", "jour")
	if s := relu(e, 0); !strings.Contains(s, "Dans 9 min : Piano") {
		t.Errorf("répété : %q", s)
	}
}
