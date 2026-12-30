// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Judo passe de chaque semaine à chaque mois : le jour annulé n'est plus une fois, il
// n'est plus proposé à « Rétablir » ; ni « Annuler cette fois » un jour sans judo.
func TestFoisQuiNExistentPlus(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d := minuit(essai.Maintenant()).AddDate(0, 0, 2)
	cle := func(j int) string { return d.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "repetition": "semaine"})
	marie.Post("/agenda/1/sauter", map[string]string{"jour": cle(7)})
	const annuler = `action="/agenda/1/sauter"`
	if _, p := marie.Get("/agenda/1?jour=" + cle(0)); !strings.Contains(p, "annulée</small>") || !strings.Contains(p, annuler) {
		t.Fatal("fois annulée absente, ou bouton absent")
	}
	if _, p := marie.Get("/agenda/1?jour=" + cle(7)); strings.Contains(p, annuler) {
		t.Error("« Annuler cette fois » sur une fois déjà annulée")
	}
	if _, p := marie.Get("/agenda/1?jour=" + cle(1)); strings.Contains(p, annuler) {
		t.Error("« Annuler cette fois » un jour sans judo")
	}
	marie.Post("/agenda/1", map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "repetition": "mois"})
	if _, p := marie.Get("/agenda/1"); strings.Contains(p, "annulée</small>") {
		t.Error("un jour qui n'est plus une fois est encore à rétablir")
	}
}

// Événement noté pendant la minute de son rappel (17:00:40, « 15 min avant »
// 17:15) : le rappel part.
func TestRappelAvantMinuteDeCreation(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	ctx := t.Context()
	d := minuit(essai.Maintenant()).AddDate(0, 0, 2)
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Bus", "date": d.Format("2006-01-02"), "heure_debut": "17:15", "rappel_avant": "15min"})
	dix7h := time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, d.Location())
	m := &Module{a: a}
	for _, x := range []struct{ apres, veut int }{{60, 0}, {40, 1}} {
		if _, err := a.DB.ExecContext(ctx, "UPDATE evenements SET cree_le = ?", dix7h.Unix()+int64(x.apres)); err != nil {
			t.Fatal(err)
		}
		if l := m.rappelsAvantDus(ctx, dix7h.Add(time.Minute)); len(l) != x.veut {
			t.Errorf("créé %d s après l'heure : %d rappel", x.apres, len(l))
		}
	}
}
