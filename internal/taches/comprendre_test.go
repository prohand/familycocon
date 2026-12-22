// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
)

func TestComprendre(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, paris) // lundi 21 décembre, 10 h
	membres := []donnees.Membre{{ID: 1, Nom: "Marie"}, {ID: 2, Nom: "Léa"}, {ID: 3, Nom: "Tom"}, {ID: 4, Nom: "Marie Claire"},
		{ID: 5, Nom: "Paul"}, {ID: 6, Nom: "Paul"}}
	cas := []struct {
		texte, titre, date, heure, regle string
		membre                           int64
		important                        bool
	}{
		{"Poubelles demain 18h Léa", "Poubelles", "2026-12-22", "18:00", "", 2, false},
		{"poubelles DEMAIN à 18h30 lea", "poubelles", "2026-12-22", "18:30", "", 2, false},
		{"Poubelles demain 18h pour Léa", "Poubelles", "2026-12-22", "18:00", "", 2, false},
		{"Ranger @Tom le garage", "Ranger le garage", "", "", "", 3, false},
		{"Vaisselle @Marie Claire ce soir", "Vaisselle", "2026-12-21", "19:00", "", 4, false},
		{"Dîner ce soir 20h", "Dîner", "2026-12-21", "20:00", "", 0, false},
		{"Demain, appeler le plombier", "appeler le plombier", "2026-12-22", "", "", 0, false},
		{"Appeler demain le plombier", "Appeler le plombier", "2026-12-22", "", "", 0, false},
		{"Dentiste après-demain 9:15", "Dentiste", "2026-12-23", "09:15", "", 0, false},
		{"Marché samedi", "Marché", "2026-12-26", "", "", 0, false},
		{"Réunion lundi", "Réunion", "2026-12-28", "", "", 0, false},
		{"Jardin ce week-end", "Jardin", "2026-12-26", "", "", 0, false},
		{"Cadeaux 24/12", "Cadeaux", "2026-12-24", "", "", 0, false},
		{"Galette 6/1", "Galette", "2027-01-06", "", "", 0, false},
		{"Impôts le 24 janvier 2027", "Impôts", "2027-01-24", "", "", 0, false},
		{"Loyer le 5", "Loyer", "2027-01-05", "", "", 0, false},
		{"Contrôle dans 3 semaines !!", "Contrôle", "2027-01-11", "", "", 0, true},
		{"Pain 8h", "Pain", "2026-12-22", "08:00", "", 0, false}, // 8 h est passée
		{"Goûter à midi", "Goûter", "2026-12-21", "12:00", "", 0, false},
		{"Piscine tous les mercredis 14h Tom", "Piscine", "", "14:00", "jours:3", 3, false},
		{"Litière chaque jour", "Litière", "", "", "jour", 0, false},
		{"Loyer le 5 du mois", "Loyer", "", "", "lemois:5:2026-12-21", 0, false},
		{"Filtre tous les 10 jours", "Filtre", "", "", "tous:10j:2026-12-21", 0, false},
		// Ce qui ne doit PAS être compris.
		{"Cadeau Léa", "Cadeau Léa", "", "", "", 0, false},
		{"Emmener Léa demain", "Emmener Léa", "2026-12-22", "", "", 0, false},
		{"Appeler le docteur demain Paul", "Appeler le docteur Paul", "2026-12-22", "", "", 0, false}, // deux Paul : lequel ?
		{"Sport 1h", "Sport 1h", "", "", "", 0, false},
		{"Réviser le cours de demain matin", "Réviser le cours de demain matin", "", "", "", 0, false},
		{"Ranger 31/2", "Ranger 31/2", "", "", "", 0, false},
		{"Truc le 40 du mois", "Truc le 40 du mois", "", "", "", 0, false},
		{"Truc tous les 900 jours", "Truc tous les 900 jours", "", "", "", 0, false},
		{"Demain", "Demain", "", "", "", 0, false},
		{"Demain 18h", "Demain", "2026-12-21", "18:00", "", 0, false},
		{"!!", "!!", "", "", "", 0, false},
		{"@Léa", "@Léa", "", "", "", 0, false},
		{"", "", "", "", "", 0, false},
	}
	for _, x := range cas {
		got := comprendre(x.texte, lundi, membres)
		var membre int64
		if got.Membre != nil {
			membre = got.Membre.ID
		}
		if got.Titre != x.titre || got.Date != x.date || got.Heure != x.heure || got.Regle.String() != x.regle || membre != x.membre || got.Important != x.important {
			t.Errorf("%q → titre %q, date %q, heure %q, règle %q, membre %d, important %v", x.texte, got.Titre, got.Date, got.Heure, got.Regle.String(), membre, got.Important)
		}
	}
	if s := comprendre("Poubelles demain 18h Léa !!", lundi, membres).Resume(lundi); s != "demain à 18:00 · pour Léa · importante" {
		t.Errorf("résumé : %q", s)
	}
	if s := comprendre("Marché samedi", lundi, membres).Resume(lundi); s != "samedi 26/12" {
		t.Errorf("résumé : %q", s)
	}
}

// Aucun texte ne doit faire planter la lecture.
func FuzzComprendre(f *testing.F) {
	for _, s := range []string{"Poubelles demain 18h Léa", "@ @ @Léa", "le 1er", "pour pour Léa 18h", "à à à 24/12/9999 !!"} {
		f.Add(s)
	}
	membres := []donnees.Membre{{ID: 1, Nom: "Léa"}, {ID: 2, Nom: "Marie Claire"}}
	f.Fuzz(func(t *testing.T, s string) {
		comprendre(s, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), membres).Resume(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	})
}
