// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"testing"

	"familycocon/internal/essai"
)

// « Tous les mardis » passé au mercredi : la fois annulée suit, le cours ne
// revient pas.
func TestCertainsJoursChangeDeJour(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda")
	marie.Post("/agenda/rapide", map[string]string{"texte": "Piano tous les mardis 17h-18h"})
	var rep string
	if err := a.DB.QueryRow("SELECT repetition FROM evenements").Scan(&rep); err != nil || rep != "jours:2" {
		t.Fatalf("%q %v", rep, err)
	}
	auj := essai.Maintenant()
	mardi := auj.AddDate(0, 0, -int(auj.Weekday()+6)%7+1+14) // le mardi, dans deux semaines
	jour, apres := mardi.Format("2006-01-02"), mardi.AddDate(0, 0, 1).Format("2006-01-02")
	if code, p := marie.Post("/agenda/1/sauter", map[string]string{"jour": jour}); code != 200 {
		t.Fatal(code, p)
	}
	if code, p := marie.Post("/agenda/1", map[string]string{"titre": "Piano", "date": auj.Format("2006-01-02"), "heure_debut": "17:00", "heure_fin": "18:00",
		"repetition": "jours", "rjour3": "1"}); code != 200 {
		t.Fatal(code, p)
	}
	var garde string
	if err := a.DB.QueryRow("SELECT jour FROM evenements_exceptions").Scan(&garde); err != nil || garde != apres {
		t.Errorf("annulé le mardi %s : %q après le passage au mercredi, attendu %s : le cours annulé revient", jour, garde, apres)
	}
}
