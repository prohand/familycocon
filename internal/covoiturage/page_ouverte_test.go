// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"testing"

	"familycocon/internal/essai"
)

// Paul recale le tour (« c'est aux Martin ») pendant que Marie note leur
// téléphone : le tour reste recalé.
func TestPageOuverteGardeLeTourRecale(t *testing.T) {
	for _, rotation := range []string{parSemaine, parJour} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		paul := essai.Parent(t, srv, marie, "Paul")
		auj := essai.Maintenant()
		// Deux semaines plus tôt : c'est à nous aujourd'hui.
		planTest(t, a.Q, rotation, auj.AddDate(0, 0, -14).Format(formatJour))
		if _, err := a.DB.Exec("UPDATE covoiturages SET aller = '23:59'"); err != nil {
			t.Fatal(err)
		}
		_, page := marie.Get("/covoiturage/1/modifier")
		paul.Get("/covoiturage/1")
		if code, p := paul.Post("/covoiturage/1/recaler", map[string]string{"qui": "2"}); code != 200 {
			t.Fatal(code, p)
		}
		m := &Module{a: a}
		avant := [2]string{quiLe(t, m, auj, aller), quiLe(t, m, auj.AddDate(0, 0, 7), aller)}
		v := essai.Formulaire(t, page, "/covoiturage/1")
		v.Set("f1_tel", "06 12 34 56 78")
		if code, p := marie.PostValeurs("/covoiturage/1", v); code != 200 {
			t.Fatal(code, p)
		}
		apres := [2]string{quiLe(t, m, auj, aller), quiLe(t, m, auj.AddDate(0, 0, 7), aller)}
		var tel string
		_ = a.DB.QueryRow("SELECT tel FROM covoiturages_familles WHERE id = 2").Scan(&tel)
		if avant[0] != "Martin" || apres != avant || tel == "" {
			t.Errorf("%s : aujourd'hui et dans une semaine %q, attendu %q (tél. des Martin %q)", rotation, apres, avant, tel)
		}
	}
}
