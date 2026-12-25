// SPDX-License-Identifier: GPL-3.0-or-later

package nounou

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestMinutes(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		j, a, d string
		n       int
		s       string
	}{{"2026-06-01", "08:30", "17:00", 510, "8 h 30"}, {"2026-06-01", "20:00", "00:30", 270, "4 h 30"}, {"2026-06-01", "08:00", "08:45", 45, "45 min"},
		{"2026-06-01", "08:00", "10:00", 120, "2 h"}, {"2026-06-01", "08:00", "", 0, "0 min"}, {"2026-06-01", "08:00", "08:00", 0, "0 min"},
		// Nuits du changement d'heure : une heure de plus en octobre, de moins en mars.
		{"2026-10-24", "20:00", "04:00", 540, "9 h"}, {"2027-03-27", "20:00", "04:00", 420, "7 h"}, {"2026-10-31", "20:00", "04:00", 480, "8 h"}} {
		if n := minutes(x.j, x.a, x.d, paris); n != x.n || Duree(n) != x.s {
			t.Errorf("%s, %s → %s : %d %s", x.j, x.a, x.d, n, Duree(n))
		}
	}
}

func TestNounou(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	jour := auj.Format(formatJour)
	marie.Get("/nounou")
	if _, p := marie.Post("/nounou", map[string]string{"nom": "Sonia"}); !strings.Contains(p, "🏠 Arrivée") {
		t.Fatal("nouvelle nounou")
	}
	if code, p := lea.Get("/nounou"); code == 200 && strings.Contains(p, "Sonia") {
		t.Error("Léa voit les heures")
	}
	// Arrivée, une seule fois même notée par les deux parents.
	if _, p := marie.Post("/nounou/1/arrivee", nil); !strings.Contains(p, "est là depuis") || !strings.Contains(p, "👋 Départ") {
		t.Error("arrivée")
	}
	marie.Post("/nounou/1/arrivee", nil)
	if l, _ := a.Q.HeuresOuvertes(t.Context(), 1); len(l) != 1 {
		t.Errorf("deux arrivées : %d", len(l))
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "Sonia · depuis") {
		t.Error("tuile")
	}
	if _, p := marie.Post("/nounou/1/depart", nil); !strings.Contains(p, "🏠 Arrivée") {
		t.Error("départ")
	}
	if code, _ := marie.Post("/nounou/1/depart", nil); code != http.StatusConflict {
		t.Errorf("second départ : %d", code)
	}
	marie.Post("/nounou/1/heures/1/supprimer", nil)
	// Heures saisies à la main.
	for nom, x := range map[string]map[string]string{
		"sans départ": {"jour": jour, "arrivee": "08:00"}, "même heure": {"jour": jour, "arrivee": "08:00", "depart": "08:00"},
		"futur": {"jour": auj.AddDate(0, 0, 1).Format(formatJour), "arrivee": "08:00", "depart": "09:00"}, "heure folle": {"jour": jour, "arrivee": "25:00", "depart": "26:00"},
	} {
		if code, _ := marie.Post("/nounou/1/heures", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	marie.Post("/nounou/1/heures", map[string]string{"jour": jour, "arrivee": "08:30", "depart": "17:00", "note": "Goûter"})
	_, p := marie.Post("/nounou/1/heures", map[string]string{"jour": jour, "arrivee": "20:00", "depart": "00:30"})
	if !strings.Contains(p, "13 h") || !strings.Contains(p, "le lendemain") || !strings.Contains(p, "1 jour<") {
		t.Error("total du mois")
	}
	if code, _ := marie.Post("/nounou/1/heures", map[string]string{"jour": jour, "arrivee": "20:00", "depart": "23:00"}); code != http.StatusConflict {
		t.Errorf("même arrivée : %d", code)
	}
	if code, p := marie.Get("/nounou/1/csv"); code != 200 || !strings.Contains(p, "08:30;17:00;8:30;Goûter") || !strings.Contains(p, "Total;;;13:00") {
		t.Errorf("fichier : %d %s", code, p)
	}
	if _, p := marie.Get("/nounou/1/releve"); !strings.Contains(p, "Total : 13 h") {
		t.Error("relevé")
	}
	// Départ oublié il y a deux jours : pas de nuit comptée, on peut corriger.
	hier := auj.AddDate(0, 0, -2).Format(formatJour)
	if _, err := a.Q.CreerHeures(t.Context(), donnees.CreerHeuresParams{NounouID: 1, Jour: hier, Arrivee: "08:00"}); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/nounou"); !strings.Contains(p, "Départ pas noté") || !strings.Contains(p, "🏠 Arrivée") {
		t.Error("départ oublié")
	}
	if _, p := marie.Post("/nounou/1/heures/4", map[string]string{"jour": hier, "arrivee": "08:00", "depart": "12:00"}); strings.Contains(p, "Départ pas noté") {
		t.Error("départ complété")
	}
	marie.Post("/nounou/1", map[string]string{"nom": "Sonia B."})
	if _, p := marie.Post("/nounou/1/supprimer", nil); !strings.Contains(p, "Qui garde les enfants") {
		t.Error("supprimée")
	}
}

// Départ touché par erreur dans la minute de l'arrivée, puis arrivée notée à
// nouveau : la nounou est là.
func TestArriveeApresDepartParErreur(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/nounou")
	marie.Post("/nounou", map[string]string{"nom": "Sonia"})
	marie.Post("/nounou/1/arrivee", nil)
	marie.Post("/nounou/1/depart", nil)
	_, p := marie.Post("/nounou/1/arrivee", nil)
	if l, _ := a.Q.HeuresOuvertes(t.Context(), 1); len(l) != 1 || !strings.Contains(p, "👋 Départ") {
		t.Errorf("%d arrivée ouverte, 1 attendue", len(l))
	}
}

// Nuit du changement d'heure : une heure de plus, partout.
func TestHeuresNuitDuChangement(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/nounou")
	marie.Post("/nounou", map[string]string{"nom": "Sonia"})
	if _, p := marie.Post("/nounou/1/heures", map[string]string{"jour": "2025-10-25", "arrivee": "20:00", "depart": "04:00"}); !strings.Contains(p, "Heures notées : 9 h") {
		t.Error("message")
	}
	if _, p := marie.Get("/nounou?mois=2025-10"); !strings.Contains(p, "9 h") {
		t.Error("total du mois")
	}
	if _, p := marie.Get("/nounou/1/releve?mois=2025-10"); !strings.Contains(p, "Total : 9 h") {
		t.Error("relevé imprimé")
	}
	if _, p := marie.Get("/nounou/1/csv?mois=2025-10"); !strings.Contains(p, "Total;;;9:00") {
		t.Errorf("relevé CSV : %s", p)
	}
}
