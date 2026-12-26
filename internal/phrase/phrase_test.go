// SPDX-License-Identifier: GPL-3.0-or-later

package phrase

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

func TestLire(t *testing.T) {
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
		// Un jour et une répétition : elle part de ce jour, dans les deux sens.
		{"Déclarer les impôts le 15 mai chaque année", "Déclarer les impôts", "", "", "tous:12m:2027-05-15", 0, false},
		{"Chaque année le 15 mai déclarer les impôts", "déclarer les impôts", "", "", "tous:12m:2027-05-15", 0, false},
		{"Vidange tous les 6 mois le 3 mars 9h Tom", "Vidange", "", "09:00", "tous:6m:2027-03-03", 3, false},
		{"Filtre demain tous les 10 jours", "Filtre", "", "", "tous:10j:2026-12-22", 0, false},
		{"Payer le loyer le 5 chaque mois", "Payer le loyer", "", "", "lemois:5:2026-12-21", 0, false},
		{"Payer le loyer chaque mois le 5", "Payer le loyer", "", "", "lemois:5:2026-12-21", 0, false},
		{"Loyer le 40 chaque mois", "Loyer le 40", "", "", "mois", 0, false},
		{"Truc le 15 mai chaque semaine", "Truc le 15 mai", "", "", "semaine", 0, false},
		// Relecture du 22/12 : un vrai jour n'est jamais remplacé par aujourd'hui.
		{"Dentiste mardi 29 décembre 14h", "Dentiste", "2026-12-29", "14:00", "", 0, false},
		{"Dentiste le mardi 29/12 14h", "Dentiste", "2026-12-29", "14:00", "", 0, false},
		{"Dentiste mardi 29 14h", "Dentiste", "2026-12-29", "14:00", "", 0, false},
		{"Dentiste 24 décembre 14h", "Dentiste", "2026-12-24", "14:00", "", 0, false},
		{"Dentiste le jeudi 14h", "Dentiste", "2026-12-24", "14:00", "", 0, false},
		{"Dentiste lundi 29 décembre 14h", "Dentiste lundi", "2026-12-29", "14:00", "", 0, false}, // le 29 est un mardi
		{"Dentiste le 31 avril 14h", "Dentiste le 31 avril", "", "14:00", "", 0, false},
		{"Dîner samedi soir 20h", "Dîner", "2026-12-26", "20:00", "", 0, false},
		{"Dîner samedi soir", "Dîner", "2026-12-26", "19:00", "", 0, false},
		{"Piscine demain matin 10h", "Piscine", "2026-12-22", "10:00", "", 0, false},
		{"Piscine demain matin", "Piscine (matin)", "2026-12-22", "", "", 0, false},
		{"Appeler demain matin le plombier", "Appeler le plombier (matin)", "2026-12-22", "", "", 0, false},
		{"Cinéma 20h ce soir", "Cinéma", "2026-12-21", "20:00", "", 0, false},
		{"Ce soir 20h cinéma", "cinéma", "2026-12-21", "20:00", "", 0, false},
		{"Judo les mercredis 17h", "Judo", "", "17:00", "jours:3", 0, false},
		{"Judo mardi toutes les semaines 17h", "Judo", "", "17:00", "jours:2", 0, false},
		{"Piscine tous les samedis matin 10h", "Piscine", "", "10:00", "jours:6", 0, false},
		{"Vaisselle tous les soirs", "Vaisselle", "", "19:00", "jour", 0, false},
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
		{"Demain 18h", "Demain", "", "18:00", "", 0, false}, // surtout pas aujourd'hui
		{"!!", "!!", "", "", "", 0, false},
		{"@Léa", "@Léa", "", "", "", 0, false},
		{"", "", "", "", "", 0, false},
	}
	for _, x := range cas {
		got := Lire(x.texte, lundi, membres, Options{})
		var membre int64
		if got.Membre != nil {
			membre = got.Membre.ID
		}
		if got.Titre != x.titre || got.Date != x.date || got.Heure != x.heure || got.Regle.String() != x.regle || membre != x.membre || got.Important != x.important {
			t.Errorf("%q → titre %q, date %q, heure %q, règle %q, membre %d, important %v", x.texte, got.Titre, got.Date, got.Heure, got.Regle.String(), membre, got.Important)
		}
	}
	if s := Lire("Poubelles demain 18h Léa !!", lundi, membres, Options{}).Resume(lundi); s != "demain à 18:00 · pour Léa · importante" {
		t.Errorf("résumé : %q", s)
	}
	if s := Lire("Impôts le 15 mai chaque année", lundi, membres, Options{}).Resume(lundi); s != "tous les 12 mois à partir du 15/05/2027" {
		t.Errorf("résumé : %q", s)
	}
	if s := Lire("Marché samedi", lundi, membres, Options{}).Resume(lundi); s != "samedi 26/12" {
		t.Errorf("résumé : %q", s)
	}
}

// « Ce soir » écrit après 19 h : pas une heure déjà passée.
func TestCeSoirPasse(t *testing.T) {
	soir := time.Date(2026, 12, 21, 20, 30, 0, 0, time.UTC)
	if x := Lire("Appeler Mamie ce soir", soir, nil, Options{}); x.Date != "2026-12-21" || x.Heure != "" || x.Titre != "Appeler Mamie (soir)" {
		t.Errorf("%+v", x)
	}
}

// Aucun texte ne doit faire planter la lecture.
func FuzzLire(f *testing.F) {
	for _, s := range []string{"Poubelles demain 18h Léa", "@ @ @Léa", "le 1er", "pour pour Léa 18h", "à à à 24/12/9999 !!", "Ski du 28/12 au 3/1 14h-16h", "x du 1 au 1"} {
		f.Add(s)
	}
	membres := []donnees.Membre{{ID: 1, Nom: "Léa"}, {ID: 2, Nom: "Marie Claire"}}
	f.Fuzz(func(t *testing.T, s string) {
		lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		Lire(s, lundi, membres, Options{}).Resume(lundi)
		Lire(s, lundi, membres, Options{Agenda: true}).Resume(lundi)
	})
}

// L'agenda : une fin, un jour et une répétition ensemble.
func TestLireAgenda(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, paris) // lundi 21 décembre, 10 h
	membres := []donnees.Membre{{ID: 2, Nom: "Léa"}}
	for _, x := range []struct{ texte, titre, date, fin, heure, heureFin, regle string }{
		{"Dentiste mardi 14h Léa", "Dentiste", "2026-12-22", "", "14:00", "", ""},
		{"Réunion jeudi 14h-16h", "Réunion", "2026-12-24", "", "14:00", "16:00", ""},
		{"Réunion jeudi de 14h30 à 16h", "Réunion", "2026-12-24", "", "14:30", "16:00", ""},
		{"Réunion jeudi 14h - 16h", "Réunion", "2026-12-24", "", "14:00", "16:00", ""},
		{"Soirée samedi 20h-1h", "Soirée", "2026-12-26", "", "20:00", "01:00", ""},
		{"Vacances du 12 au 19 juillet", "Vacances", "2027-07-12", "2027-07-19", "", "", ""},
		{"Ski du 28 décembre au 3 janvier", "Ski", "2026-12-28", "2027-01-03", "", "", ""},
		{"Ski du 28/12 au 3/1", "Ski", "2026-12-28", "2027-01-03", "", "", ""},
		{"Stage du 28 au 3", "Stage", "2026-12-28", "2027-01-03", "", "", ""},
		{"Judo mercredi 17h chaque semaine", "Judo", "2026-12-23", "", "17:00", "", "semaine"},
		{"Judo tous les mardis et jeudis 17h", "Judo", "", "", "17:00", "", "jours:2,4"},
		{"Fête de Jules le 24 janvier chaque année", "Fête de Jules", "2027-01-24", "", "", "", "tous:12m:2026-12-21"},
		{"Judo mardi toutes les semaines 17h", "Judo", "2026-12-22", "", "17:00", "", "semaine"},
		{"Réunion jeudi 14-16h", "Réunion", "2026-12-24", "", "14:00", "16:00", ""},
		{"Randonnée samedi 2-3h", "Randonnée samedi 2-3h", "", "", "", "", ""},
		// Pas compris : reste dans le titre, jamais à moitié.
		{"Stage du 31 au 31 juillet", "Stage du 31 au 31 juillet", "", "", "", "", ""},
		{"Stage du 12/7 au 40/7", "Stage du 12/7 au 40/7", "", "", "", "", ""},
		{"Urgent demain !!", "Urgent !!", "2026-12-22", "", "", "", ""},
	} {
		got := Lire(x.texte, lundi, membres, Options{Agenda: true})
		if got.Titre != x.titre || got.Date != x.date || got.DateFin != x.fin || got.Heure != x.heure || got.HeureFin != x.heureFin || got.Regle.String() != x.regle {
			t.Errorf("%q → titre %q, du %q au %q, de %q à %q, règle %q", x.texte, got.Titre, got.Date, got.DateFin, got.Heure, got.HeureFin, got.Regle.String())
		}
	}
	// Une répétition refusée reste dans le titre.
	refus := Options{Agenda: true, Accepte: func(repetition.Regle) bool { return false }}
	if got := Lire("Filtre tous les 10 jours", lundi, nil, refus); got.Regle.Repete() || got.Titre != "Filtre tous les 10 jours" {
		t.Errorf("règle refusée : %+v", got)
	}
	if s := Lire("Ski du 28/12 au 3/1", lundi, nil, Options{Agenda: true}).Resume(lundi); s != "du 28/12 au 03/01/2027" {
		t.Errorf("résumé : %q", s)
	}
}
