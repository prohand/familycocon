// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"fmt"
	"testing"

	"familycocon/internal/donnees"
)

func TestGarde(t *testing.T) {
	// Arrivée le vendredi 1er janvier 2027 ; réglé le mardi 5.
	g := Garde{Garde: donnees.Garde{MembreID: 2, Debut: "2027-01-01", Depuis: "2027-01-05", Chez: "Papa"}, echanges: map[string]bool{}}
	dire := func(jour string, n int) string {
		s := ""
		for _, x := range g.absences(jour)[:n] {
			s += x.Du + "/" + x.Au + " "
		}
		return s
	}
	// Les vendredis du changement comptent à la maison (9 au 14, pas 8 ni 15).
	if s := dire("2027-01-05", 2); s != "2027-01-09/2027-01-14 2027-01-23/2027-01-28 " {
		t.Error(s)
	}
	if s := dire("2027-01-14", 1); s != "2027-01-09/2027-01-14 " {
		t.Error("dernier jour :", s)
	}
	if s := dire("2027-01-15", 1); s != "2027-01-23/2027-01-28 " {
		t.Error("jour du retour :", s)
	}
	l := Absences(g.absences("2027-01-05"))
	if l.Absent(2, "2027-01-08") || !l.Absent(2, "2027-01-09") || !l.ChezAutre(2, "2027-01-14") || l.Absent(2, "2027-01-15") {
		t.Error("jours du changement")
	}
	// Semaine du 15 échangée : trois semaines de suite chez Papa, un seul séjour.
	g.echanges["2027-01-15"] = true
	if s := dire("2027-01-05", 2); s != "2027-01-09/2027-01-28 2027-02-06/2027-02-11 " {
		t.Error("échange :", s)
	}
	// Avant la date de départ : les semaines remontent aussi.
	if s := g.Semaines("2026-12-31", 2); s[0].Debut.Day() != 25 || s[0].Ici || !s[1].Ici {
		t.Errorf("avant : %v", s)
	}
	// Réglé au milieu d'une semaine chez l'autre : pas d'absence dans le passé.
	g.Depuis, g.echanges = "2027-01-12", nil
	if s := dire("2026-06-01", 1); s != "2027-01-12/2027-01-14 " {
		t.Error("depuis :", s)
	}
	if s := fmt.Sprint(Enumerer(nil), Enumerer([]string{"a"}), Enumerer([]string{"a", "b", "c"})); s != "aa, b et c" {
		t.Error(s)
	}
}
