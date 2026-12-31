// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"testing"

	"familycocon/internal/essai"
)

// Un jour chacun (nous, Durand, Petit). Les Durand ont fait les trajets
// d'aujourd'hui, puis quittent le tour : demain, c'est aux Petit.
func TestFamilleEnleveeApresSonTrajet(t *testing.T) {
	auj := essai.Maintenant()
	if auj.Format("15:04") < "00:03" {
		t.Skip("trajets du jour pas encore passés")
	}
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	f := map[string]string{"nom": "École", "aller": "00:01", "retour": "00:02", "rotation": "jour", "vacances": "1",
		"depuis": auj.AddDate(0, 0, -1).Format(formatJour), "f0_nom": "Nous", "f0_nous": "1", "f1_nom": "Durand", "f2_nom": "Petit"}
	for _, j := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		f["jour"+j] = "1"
	}
	if code, p := marie.Post("/covoiturage", f); code != 200 {
		t.Fatal(code, p)
	}
	_, page := marie.Get("/covoiturage/1/modifier")
	v := essai.Formulaire(t, page, "/covoiturage/1")
	v.Set("f1_nom", "")
	if code, p := marie.PostValeurs("/covoiturage/1", v); code != 200 {
		t.Fatal(code, p)
	}
	l, err := (&Module{a: a}).plans(t.Context(), 1)
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	demain := minuit(auj).AddDate(0, 0, 1)
	if tr := l[0].trajets(demain, demain.AddDate(0, 0, 1), nil); len(tr) == 0 || tr[0].Nom != "Petit" {
		t.Errorf("demain : %+v, attendu Petit : son tour a sauté", tr)
	}
}
