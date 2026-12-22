// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestFeries(t *testing.T) {
	jour := func(s string) time.Time { j, _ := time.Parse("2006-01-02", s); return j }
	for s, nom := range map[string]string{
		"2027-03-29": "Lundi de Pâques", "2027-05-06": "Ascension", "2027-05-17": "Lundi de Pentecôte", // Pâques : 28 mars 2027
		"2024-04-01": "Lundi de Pâques", "2025-04-21": "Lundi de Pâques", "2026-04-06": "Lundi de Pâques", "2038-04-26": "Lundi de Pâques",
		"2026-12-25": "Noël", "2026-07-14": "Fête nationale", "2026-12-26": "", "2027-03-26": "", "2027-03-28": "",
	} {
		if f := Ferie(jour(s), "france"); f != nom {
			t.Errorf("%s : %q, attendu %q", s, f, nom)
		}
	}
	if Ferie(jour("2027-03-26"), "alsace") != "Vendredi saint" || Ferie(jour("2026-12-26"), "alsace") != "Saint-Étienne" {
		t.Error("jours d'Alsace-Moselle")
	}
	if Ferie(jour("2026-12-25"), "") != "" {
		t.Error("férié montré alors qu'il est masqué")
	}
}

// Zone choisie : l'agenda officiel est lu, et montré en étiquette (pas en
// événement) ; changer de zone remplace ; un enfant ne règle rien.
func TestVacancesScolaires(t *testing.T) {
	auj := essai.Maintenant()
	ics := "BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\nUID:1\r\nDTSTART;VALUE=DATE:" + auj.AddDate(0, 0, -1).Format("20060102") + "\r\nDTEND;VALUE=DATE:" + auj.AddDate(0, 0, 3).Format("20060102") + "\r\nSUMMARY:Vacances d'essai\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:2\r\nDTSTART;VALUE=DATE:" + auj.AddDate(0, 0, -1).Format("20060102") + "\r\nDTEND;VALUE=DATE:" + auj.AddDate(0, 0, 3).Format("20060102") + "\r\nSUMMARY:Vacances d'Été(prérentrée Enseignants)\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	var lus []string
	faux := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lus = append(lus, r.URL.Path)
		w.Write([]byte(ics))
	}))
	defer faux.Close()
	icsPermettreLocal = true
	ancienne := adresseVacances
	adresseVacances = faux.URL + "/"
	t.Cleanup(func() { icsPermettreLocal, adresseVacances = false, ancienne })

	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if code, _ := lea.Post("/agenda/vacances", map[string]string{"zone": "a"}); code != 403 {
		t.Fatalf("un enfant règle les vacances : %d", code)
	}
	marie.Get("/agenda/abonnements")
	if code, _ := marie.Post("/agenda/vacances", map[string]string{"zone": "z", "feries": "france"}); code != 400 {
		t.Fatalf("zone inconnue : %d", code)
	}
	if code, p := marie.Post("/agenda/vacances", map[string]string{"zone": "a", "feries": "alsace"}); code != 200 || !strings.Contains(p, `value="a" selected`) || !strings.Contains(p, `value="alsace" selected`) {
		t.Fatalf("zone A : %d\n%s", code, p)
	}
	_, p := lea.Get("/agenda")
	if n := strings.Count(p, "🏖️ Vacances d&#39;essai"); n < 1 || strings.Contains(p, "Enseignants") || strings.Contains(p, "ligne evt") {
		t.Fatalf("semaine : %d étiquettes\n%s", n, p)
	}
	if _, p = lea.Get("/agenda?vue=mois"); !strings.Contains(p, " vacances") {
		t.Fatal("mois : jours de vacances sans couleur")
	}
	if _, p = lea.Get("/"); !strings.Contains(p, "· 🏖️ Vacances d&#39;essai") {
		t.Fatal("accueil : vacances absentes de la date")
	}
	// Même zone : pas relue. Autre zone : remplace.
	marie.Post("/agenda/vacances", map[string]string{"zone": "a", "feries": "france"})
	marie.Post("/agenda/vacances", map[string]string{"zone": "c", "feries": "france"})
	if strings.Join(lus, " ") != "/Zone-A.ics /Zone-C.ics" {
		t.Fatalf("lectures : %v", lus)
	}
	var n int
	a.DB.QueryRow(`SELECT count(*) FROM agenda_abonnements`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d calendriers, 1 attendu", n)
	}
	marie.Post("/agenda/vacances", map[string]string{"zone": "", "feries": ""})
	if _, p = lea.Get("/agenda"); strings.Contains(p, "Vacances d&#39;essai") {
		t.Fatal("vacances encore là")
	}
}
