// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"testing"
	"time"

	"familycocon/internal/essai"
)

func quiLe(t *testing.T, m *Module, jour time.Time, sens string) string {
	t.Helper()
	l, err := m.plans(t.Context(), 1)
	if err != nil || len(l) == 0 {
		t.Fatal(err)
	}
	for _, x := range l[0].trajets(minuit(jour), minuit(jour).AddDate(0, 0, 1), nil) {
		if x.Sens == sens {
			return x.Nom
		}
	}
	return ""
}

// 19 h : demain c'est Martin, rien à dire. 19 h 30 : on échange, c'est à nous.
func TestRevueEchangeApresLeRappel(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	planTest(t, a.Q, parJour, auj.Format(formatJour))
	m := &Module{a: a}
	soir := time.Date(auj.Year(), auj.Month(), auj.Day(), 19, 1, 0, 0, auj.Location())
	dire := func(quand time.Time, veut int) {
		t.Helper()
		l, _ := a.Q.CovoituragesARappeler(t.Context())
		if _, r, err := m.aRappeler(t.Context(), l, quand); err != nil || len(r) != veut {
			t.Fatalf("%d rappel, attendu %d (%v)", len(r), veut, err)
		}
	}
	echange := func(qui string) {
		t.Helper()
		if code, _ := marie.Post("/covoiturage/1/fois", map[string]string{"jour": auj.AddDate(0, 0, 1).Format(formatJour), "sens": "aller", "qui": qui}); code != 200 {
			t.Fatal(code)
		}
	}
	dire(soir, 0)
	echange("1")
	dire(soir.Add(30*time.Minute), 1)
	dire(soir.Add(31*time.Minute), 0) // une seule fois
	echange("1")                      // rien de changé
	dire(soir.Add(32*time.Minute), 0)
	echange("tour") // de nouveau à Martin
	dire(soir.Add(33*time.Minute), 0)
}

// « Le prochain jour, c'est à Martin », le soir, trajets du jour déjà faits.
func TestRevueRecalerLeSoir(t *testing.T) {
	for _, x := range []struct{ aller, jour string }{{"00:00", "demain"}, {"23:59", "aujourd'hui"}} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		auj := essai.Maintenant()
		if auj.Format("15:04") == "00:00" || auj.Format("15:04") == "23:59" {
			t.Skip("minute de bord")
		}
		planTest(t, a.Q, parJour, auj.AddDate(0, 0, -3).Format(formatJour))
		if _, err := a.DB.Exec("UPDATE covoiturages SET aller = ?", x.aller); err != nil {
			t.Fatal(err)
		}
		marie.Post("/covoiturage/1/recaler", map[string]string{"qui": "2"})
		jour := auj
		if x.jour == "demain" {
			jour = auj.AddDate(0, 0, 1)
		}
		if q := quiLe(t, &Module{a: a}, jour, aller); q != "Martin" {
			t.Errorf("aller %s : %s, c'est %q", x.aller, x.jour, q)
		}
	}
}

// Seulement un retour : « le retour par la famille suivante » ne compte pas.
func TestRevueRetourSeul(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	auj := essai.Maintenant()
	planTest(t, a.Q, parJour, auj.Format(formatJour))
	for _, x := range []struct{ aller, veut string }{{"", "Nous"}, {"08:00", "Martin"}} {
		if _, err := a.DB.Exec("UPDATE covoiturages SET aller = ?, retour = '17:00', alterne = 1", x.aller); err != nil {
			t.Fatal(err)
		}
		if q := quiLe(t, &Module{a: a}, auj, retour); q != x.veut {
			t.Errorf("aller %q : retour par %q, attendu %q", x.aller, q, x.veut)
		}
	}
}
