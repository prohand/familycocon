// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/covoiturage"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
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

// Le tour d'un covoiturage saute les vacances et se recompte depuis son
// premier jour : les vacances passées restent en base, sans se montrer.
func TestVacancesPasseesGardees(t *testing.T) {
	lundi := repetition.Lundi(essai.Maintenant())
	evt := func(uid, titre string, du, au int) string {
		return "BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTART;VALUE=DATE:" + lundi.AddDate(0, 0, du).Format("20060102") +
			"\r\nDTEND;VALUE=DATE:" + lundi.AddDate(0, 0, au).Format("20060102") + "\r\nSUMMARY:" + titre + "\r\nEND:VEVENT\r\n"
	}
	passees, futures := evt("1", "Vacances anciennes", -112, -105), evt("2", "Vacances prochaines", 70, 84)
	ics := passees + futures
	faux := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("BEGIN:VCALENDAR\r\n" + ics + "END:VCALENDAR\r\n"))
	}))
	defer faux.Close()
	icsPermettreLocal = true
	ancienne := adresseVacances
	adresseVacances = faux.URL + "/"
	t.Cleanup(func() { icsPermettreLocal, adresseVacances = false, ancienne })
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); covoiturage.Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/abonnements")
	marie.Post("/agenda/vacances", map[string]string{"zone": "a", "feries": ""})
	x := map[string]string{"nom": "Judo", "aller": "08:15", "rotation": "semaine", "depuis": lundi.AddDate(0, 0, -182).Format("2006-01-02"),
		"f0_nous": "1", "f0_nom": "Nous", "f1_nom": "Martin"}
	for _, j := range "1234567" {
		x["jour"+string(j)] = "1"
	}
	marie.Post("/covoiturage", x)
	// 26 semaines depuis le début, dont une de vacances : c'est à Martin.
	verifier := func(quand string) {
		t.Helper()
		var n int
		a.DB.QueryRow("SELECT count(*) FROM evenements WHERE titre = 'Vacances anciennes'").Scan(&n)
		if n != 1 {
			t.Errorf("%s : vacances passées %d fois en base, 1 attendue", quand, n)
		}
		a.DB.QueryRow("SELECT count(*) FROM evenements WHERE titre = 'Vacances prochaines'").Scan(&n)
		if n != 1 {
			t.Errorf("%s : vacances prochaines %d fois en base, 1 attendue", quand, n)
		}
		_, p := marie.Get("/covoiturage/1")
		_, suite, _ := strings.Cut(p, "Prochains trajets")
		if i, j := strings.Index(suite, "Martin"), strings.Index(suite, "À nous"); i < 0 || j < i {
			t.Errorf("%s : le tour a changé", quand)
		}
	}
	verifier("première lecture")
	ics = futures // le fichier officiel n'a plus les années passées
	marie.Get("/agenda/abonnements")
	marie.Post("/agenda/abonnements/1/relire", nil)
	verifier("fichier sans le passé")
	ics = ""
	marie.Post("/agenda/vacances", map[string]string{"zone": "b", "feries": ""})
	ics = futures
	marie.Post("/agenda/vacances", map[string]string{"zone": "c", "feries": ""})
	verifier("autre zone")
	ics = passees + futures
	ab, _ := a.Q.AbonnementsIcs(t.Context(), 1)
	marie.Post("/agenda/abonnements/"+strconv.FormatInt(ab[0].ID, 10)+"/relire", nil)
	verifier("passé revenu")

	// Pas montrées plus qu'avant ; et un agenda ordinaire reste à trois mois.
	if _, p := marie.Get("/agenda?date=" + lundi.AddDate(0, 0, -110).Format("2006-01-02")); strings.Contains(p, "Vacances anciennes") {
		t.Error("vieilles vacances dans l'agenda")
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	c := a.NouveauContexte(donnees.Membre{ID: 1, FamilleID: 1, Role: appli.RoleParent}, f, "", nil)
	m := &Module{a: a}
	if l, err := m.chercher(t.Context(), c, "vacances"); err != nil || len(l) != 1 {
		t.Errorf("recherche : %d résultats, 1 attendu (%v)", len(l), err)
	}
	marie.Post("/agenda/abonnements", map[string]string{"nom": "École", "url": faux.URL + "/ecole.ics"})
	var n int
	a.DB.QueryRow("SELECT count(*) FROM evenements WHERE titre = 'Vacances anciennes'").Scan(&n)
	if ab, _ = a.Q.AbonnementsIcs(t.Context(), 1); n != 1 || len(ab) != 2 {
		t.Errorf("agenda ordinaire : %d fois, %d agendas", n, len(ab))
	}
}
