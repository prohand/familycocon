// SPDX-License-Identifier: GPL-3.0-or-later

package phrase

import (
	"testing"
	"time"
)

// Un jour écrit mais pas compris, avec une heure : aucune date n'est inventée
// (ni aujourd'hui, ni demain).
func TestRevue1230PasDeDateInventee(t *testing.T) {
	mercredi := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, s := range []string{"Coiffeur ven 14h", "Coiffeur sam. 14h", "Coiffeur sam 14h", "Rdv 12 janv 14h", "Rdv 12 janv. à 14h", "Rdv mar 12 janv 14h", "Rdv 12.01 14h",
		"Rdv 12.01.2027 14h", "Rdv le 12-01 14h", "Rdv la semaine prochaine 14h", "Rdv le 12 à la mairie 14h", "Rdv dans une quinzaine 14h"} {
		for _, agenda := range []bool{false, true} {
			x := Lire(s, mercredi, nil, Options{Agenda: agenda})
			if x.Date == "2026-12-30" || x.Date == "2026-12-31" {
				t.Errorf("agenda %v, %q → « %s » le %s à %s", agenda, s, x.Titre, x.Date, x.Heure)
			}
		}
	}
}

// Le jour d'abord, puis « : » ou « - » : le signe ne reste pas dans le titre.
func TestRevue1230SigneAuDebut(t *testing.T) {
	mercredi := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, s := range []string{"Lundi 14h : dentiste", "Lundi 14h - dentiste", "Demain : dentiste"} {
		if x := Lire(s, mercredi, nil, Options{}); x.Titre != "dentiste" {
			t.Errorf("%q → %q", s, x.Titre)
		}
	}
}

// Les abréviations courantes et la ponctuation d'une dictée sont comprises.
func TestRevue1230JoursAbreges(t *testing.T) {
	mercredi := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, x := range []struct{ ecrit, titre, date, heure string }{
		{"Coiffeur ven 14h", "Coiffeur", "2027-01-01", "14:00"},
		{"Coiffeur sam. 14h", "Coiffeur", "2027-01-02", "14:00"},
		{"Rdv 12 janv. 14h", "Rdv", "2027-01-12", "14:00"},
		{"Rdv mar 12 janv 14h", "Rdv", "2027-01-12", "14:00"},
		{"Rdv 3 févr 9h", "Rdv", "2027-02-03", "09:00"},
		{"Rdv demain à 14h30.", "Rdv", "2026-12-31", "14:30"},
		{"Rdv après\u2011demain 9h", "Rdv", "2027-01-01", "09:00"},
		{"Impôts d'ici vendredi", "Impôts", "2027-01-01", ""},
		{"Vacances dès le 13 février", "Vacances", "2027-02-13", ""},
		{"Dentiste : lundi 14h", "Dentiste", "2027-01-04", "14:00"},
		// Des vrais mots et des prénoms : pas des jours.
		{"Appeler Sam demain", "Appeler Sam", "2026-12-31", ""},
		{"Appeler Sam 14h", "Appeler Sam", "2026-12-30", "14:00"},
		{"Soirée jeu demain 20h", "Soirée jeu", "2026-12-31", "20:00"},
		{"Sortie à la mer 14h", "Sortie à la mer", "2026-12-30", "14:00"},
		{"Acheter 3 mar", "Acheter 3 mar", "", ""},
		{"- 10 % chez Leclerc demain", "- 10 % chez Leclerc", "2026-12-31", ""},
	} {
		r := Lire(x.ecrit, mercredi, nil, Options{})
		if r.Titre != x.titre || r.Date != x.date || r.Heure != x.heure {
			t.Errorf("%q → « %s » %s %s", x.ecrit, r.Titre, r.Date, r.Heure)
		}
	}
}
