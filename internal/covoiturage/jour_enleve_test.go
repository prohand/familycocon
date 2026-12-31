// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"strconv"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Trajet fait ce matin, puis l'activité change de jour : le prochain trajet
// est à l'autre famille.
func TestJourEnleveApresLeTrajet(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	if auj.Format("15:04") == "00:00" {
		t.Skip("minute de bord")
	}
	planTest(t, a.Q, parJour, auj.AddDate(0, 0, -14).Format(formatJour))
	n, d := strconv.Itoa(repetition.NumeroJour(auj)), strconv.Itoa(repetition.NumeroJour(auj.AddDate(0, 0, 1)))
	if _, err := a.DB.Exec("UPDATE covoiturages SET aller = '00:00', jours = ?", " "+n+" "); err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	if q := quiLe(t, m, auj, aller); q != "Nous" {
		t.Fatalf("aujourd'hui : %q", q)
	}
	marie.Get("/covoiturage/1/modifier")
	if code, p := marie.Post("/covoiturage/1", map[string]string{"nom": "Judo", "jour" + d: "1", "aller": "00:00", "rotation": parJour,
		"depuis": auj.AddDate(0, 0, -14).Format(formatJour),
		"f0_nom": "Nous", "f0_nous": "1", "f0_id": "1", "f1_nom": "Martin", "f1_id": "2"}); code != 200 {
		t.Fatal(code, p)
	}
	if q := quiLe(t, m, auj.AddDate(0, 0, 1), aller); q != "Martin" {
		t.Errorf("demain : %q conduit deux fois de suite, attendu Martin", q)
	}
}
