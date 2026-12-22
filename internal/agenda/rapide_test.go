// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/phrase"
)

// Du texte au formulaire : le jour d'une répétition, la fin le lendemain.
func TestFormulaireDe(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, paris)
	accepte := phrase.Options{Agenda: true}
	for texte, attendu := range map[string]map[string]string{
		"Soirée samedi 20h-1h":                {"date": "2026-12-26", "date_fin": "2026-12-27", "heure_debut": "20:00", "heure_fin": "01:00"},
		"Judo tous les mercredis 17h":         {"date": "2026-12-21", "repetition": "jours", "rjour3": "1", "rjour1": ""},
		"Loyer le 5 du mois":                  {"date": "2027-01-05", "repetition": "mois"},
		"Loyer le 31 du mois":                 {"date": "2026-12-31", "repetition": "mois"},
		"Fête le 24 janvier chaque année":     {"date": "2027-01-24", "repetition": "an"},
		"Bilan le 24 janvier tous les 3 mois": {"date": "2027-01-24", "repetition": "trimestre"},
	} {
		f := formulaireDe(phrase.Lire(texte, lundi, nil, accepte), lundi)
		for k, v := range attendu {
			if f.Get(k) != v {
				t.Errorf("%q : %s = %q, attendu %q", texte, k, f.Get(k), v)
			}
		}
	}
	if formulaireDe(phrase.Lire("Coiffeur 14h", lundi, nil, accepte), lundi) == nil {
		t.Error("une heure seule : aujourd'hui (ou demain)")
	}
	if formulaireDe(phrase.Lire("Coiffeur", lundi, nil, accepte), lundi) != nil {
		t.Error("sans jour ni heure : à refuser")
	}
}

func TestAjoutRapideAgenda(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/agenda")
	if code, page := marie.Post("/agenda/rapide", map[string]string{"texte": "Dentiste demain 14h-15h30 Léa"}); code != 200 || !strings.Contains(page, "Dentiste") {
		t.Fatalf("ajout : %d", code)
	}
	var e donnees.Evenement
	if err := a.DB.QueryRow("SELECT id, titre, debut, fin, journee FROM evenements").Scan(&e.ID, &e.Titre, &e.Debut, &e.Fin, &e.Journee); err != nil {
		t.Fatal(err)
	}
	if e.Titre != "Dentiste" || e.Journee != 0 || e.Fin-e.Debut != 5400 {
		t.Fatalf("événement : %+v", e)
	}
	var n int
	if a.DB.QueryRow("SELECT count(*) FROM evenements_membres WHERE evenement_id = ?", e.ID).Scan(&n); n != 1 {
		t.Fatalf("%d participants", n)
	}
	// Un enfant aussi ; une journée entière sans heure.
	lea.Get("/agenda")
	lea.Post("/agenda/rapide", map[string]string{"texte": "Sortie scolaire demain"})
	if a.DB.QueryRow("SELECT journee FROM evenements WHERE titre = 'Sortie scolaire'").Scan(&n); n != 1 {
		t.Fatal("journée entière attendue")
	}
	for _, texte := range []string{"", "Dentiste", "Filtre tous les 10 jours", strings.Repeat("a", 161)} {
		if code, _ := marie.Post("/agenda/rapide", map[string]string{"texte": texte}); code != 400 {
			t.Errorf("%.20q : %d, attendu 400", texte, code)
		}
	}
	if a.DB.QueryRow("SELECT count(*) FROM evenements").Scan(&n); n != 2 {
		t.Fatalf("%d événements", n)
	}
}
