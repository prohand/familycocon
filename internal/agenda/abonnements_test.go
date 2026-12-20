// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Agenda d'école d'exemple : une journée de vacances sur plusieurs jours,
// une réunion à l'heure de Paris, une activité chaque mercredi jusqu'en juin
// avec une fois annulée et une fois déplacée, un événement annulé, une
// ligne coupée et des caractères échappés.
const icsEcole = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Ecole//FR\r\n" +
	"BEGIN:VEVENT\r\nUID:vac1\r\nDTSTART;VALUE=DATE:20270208\r\nDTEND;VALUE=DATE:20270222\r\nSUMMARY:Vacances d'hiver\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:reu1\r\nDTSTART;TZID=Europe/Paris:20270115T180000\r\nDURATION:PT1H30M\r\n" +
	"SUMMARY:Réunion parents\\, profs\r\nLOCATION:Salle 2\\; préau\r\nDESCRIPTION:Ligne 1\\nLi\r\n gne 2\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:ne pas lire\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:judo\r\nDTSTART:20270106T130000Z\r\nDTEND:20270106T140000Z\r\nRRULE:FREQ=WEEKLY;UNTIL=20270630T000000Z\r\n" +
	"EXDATE:20270113T130000Z\r\nSUMMARY:Judo\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:judo\r\nRECURRENCE-ID:20270120T130000Z\r\nDTSTART:20270121T130000Z\r\nDTEND:20270121T140000Z\r\nSUMMARY:Judo (jeudi)\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:annule\r\nDTSTART:20270110T100000Z\r\nSTATUS:CANCELLED\r\nSUMMARY:Kermesse\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:vieux\r\nDTSTART:20200110T100000Z\r\nSUMMARY:Trop vieux\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestLireICS(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	depuis := time.Date(2026, 12, 1, 0, 0, 0, 0, paris)
	l, err := lireICS(strings.NewReader(icsEcole), paris, depuis, depuis.AddDate(0, 18, 0))
	if err != nil {
		t.Fatal(err)
	}
	par := map[string]evtExterne{}
	for _, e := range l {
		par[e.Titre] = e
	}
	if len(l) != 4 {
		t.Fatalf("4 événements attendus (annulé et trop vieux retirés) : %+v", l)
	}
	v := par["Vacances d'hiver"]
	if !v.Journee || v.Debut.Format("2006-01-02 15:04") != "2027-02-08 00:00" || v.Fin.Format("2006-01-02 15:04:05") != "2027-02-21 23:59:59" {
		t.Fatalf("vacances : %+v", v)
	}
	r := par["Réunion parents, profs"]
	if r.Lieu != "Salle 2; préau" || r.Note != "Ligne 1\nLigne 2" || r.Debut.Format("15:04") != "18:00" || r.Fin.Sub(r.Debut) != 90*time.Minute {
		t.Fatalf("réunion : %+v", r)
	}
	j := par["Judo"]
	if j.Repetition != "semaine" || j.RepFin != "2027-06-30" || j.Debut.Format("15:04") != "14:00" {
		t.Fatalf("judo : %+v", j)
	}
	if strings.Join(j.Exclus, " ") != "2027-01-13 2027-01-20" {
		t.Fatalf("fois retirées du judo : %v", j.Exclus)
	}
	if d := par["Judo (jeudi)"]; d.Repetition != "" || d.Debut.Format("2006-01-02") != "2027-01-21" {
		t.Fatalf("fois déplacée : %+v", d)
	}
}

func TestRegleICS(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	d := time.Date(2027, 1, 4, 9, 0, 0, 0, paris) // un lundi
	cas := []struct{ rrule, rep, fin string }{
		{"FREQ=DAILY", "jour", ""},
		{"FREQ=WEEKLY;BYDAY=MO,TH", "jours:1,4", ""},
		{"FREQ=WEEKLY;INTERVAL=2", "2semaines", ""},
		{"FREQ=WEEKLY;COUNT=3", "semaine", "2027-01-18"},
		{"FREQ=MONTHLY;BYDAY=1MO", "mois-rang", ""},
		{"FREQ=MONTHLY;INTERVAL=3", "trimestre", ""},
		{"FREQ=YEARLY", "an", ""},
		{"FREQ=MONTHLY;BYSETPOS=-1;BYDAY=FR", "", ""}, // trop compliqué : une fois
		{"FREQ=HOURLY", "", ""},
		{"FREQ=WEEKLY;COUNT=1", "", ""},
	}
	for _, c := range cas {
		rep, fin := regleICS(c.rrule, d, paris)
		if rep != c.rep || fin != c.fin {
			t.Errorf("%s : %q %q, attendu %q %q", c.rrule, rep, fin, c.rep, c.fin)
		}
	}
}

// Le serveur ne doit pas pouvoir lire le réseau interne.
func TestAdressesInterdites(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:192.168.1.1", "255.255.255.255"} {
		if !adresseInterdite(netip.MustParseAddr(a)) {
			t.Errorf("%s devrait être refusée", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "2a00:1450:4007:80e::200e", "91.198.174.192"} {
		if adresseInterdite(netip.MustParseAddr(a)) {
			t.Errorf("%s devrait être permise", a)
		}
	}
	for lien, ok := range map[string]bool{"webcal://ecole.example/agenda.ics": true, "https://club.example/c.ics": true,
		"ftp://x.example/a.ics": false, "file:///etc/passwd": false, "http://192.168.1.10/a.ics": false,
		"http://localhost:8080/a.ics": false, "http://[::1]/a.ics": false, "": false} {
		u, msg := lienICS(lien)
		if (msg == "") != ok {
			t.Errorf("%q : %q", lien, msg)
		}
		if ok && !strings.HasPrefix(u, "https://") {
			t.Errorf("%q devient %q", lien, u)
		}
	}
	// Le contrôle se fait aussi à la connexion (nom qui pointe vers une
	// adresse interne, redirection) : ici un serveur sur 127.0.0.1.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(icsEcole)) }))
	defer srv.Close()
	m := &Module{clientICS: clientICS(false)}
	if _, err := m.telechargerICS(context.Background(), srv.URL); !errors.Is(err, errAdresseInterne) {
		t.Fatalf("adresse locale acceptée : %v", err)
	}
}

// De bout en bout : un parent s'abonne, les événements arrivent en lecture
// seule, un enfant ne voit pas la page, retirer l'agenda les retire.
func TestAbonnementICS(t *testing.T) {
	icsPermettreLocal = true
	t.Cleanup(func() { icsPermettreLocal = false })
	maintenant := time.Now()
	contenu := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:a\r\nDTSTART:" + maintenant.AddDate(0, 0, 2).UTC().Format("20060102T150405Z") +
		"\r\nSUMMARY:Sortie au musée\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	var lectures atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lectures.Add(1)
		if r.URL.Path == "/vide" {
			w.Write([]byte("<html>pas un agenda</html>"))
			return
		}
		w.Write([]byte(contenu))
	}))
	defer srv.Close()

	a, app := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, app)
	lea := essai.Enfant(t, app, marie, "Léa")
	if code, _ := lea.Get("/agenda/abonnements"); code != http.StatusForbidden {
		t.Fatalf("un enfant ne gère pas les agendas externes : %d", code)
	}
	marie.Get("/agenda/abonnements")
	if code, page := marie.Post("/agenda/abonnements", map[string]string{"nom": "École", "url": "http://localhost/a.ics"}); code != 200 ||
		!strings.Contains(page, "réseau local") {
		t.Fatalf("adresse privée acceptée : %d", code)
	}
	_, page := marie.Post("/agenda/abonnements", map[string]string{"nom": "École", "url": srv.URL + "/ecole.ics"})
	if !strings.Contains(page, "« École » : 1 événement ✓") || !strings.Contains(page, "127.0.0.1") || strings.Contains(page, "/ecole.ics") {
		t.Fatalf("abonnement :\n%s", page)
	}
	_, page = marie.Get("/agenda?vue=semaine&date=" + maintenant.AddDate(0, 0, 2).Format("2006-01-02"))
	if !strings.Contains(page, "Sortie au musée") {
		t.Fatalf("événement externe absent de l'agenda :\n%s", page)
	}
	id := essai.Trouver(t, page, `href="/agenda/(\d+)[?"]`)
	_, page = marie.Get("/agenda/" + id)
	if !strings.Contains(page, "Vient de l'agenda « École » : lecture seule") || strings.Contains(page, "/supprimer") {
		t.Fatalf("événement externe modifiable :\n%s", page)
	}
	if code, _ := marie.Post("/agenda/"+id, map[string]string{"titre": "Changé", "date": "2027-01-01"}); code == 200 {
		t.Fatal("événement externe modifié")
	}
	if code, _ := marie.Post("/agenda/"+id+"/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("événement externe supprimé : %d", code)
	}

	// Relecture en fond : rien avant 6 heures, puis relu.
	ab, _ := a.Q.AbonnementsIcs(t.Context(), 1)
	attendre := func(n int64) bool {
		for range 100 {
			if lectures.Load() == n {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
		return false
	}
	a.TachesMinute(t.Context(), maintenant)
	time.Sleep(100 * time.Millisecond)
	if lectures.Load() != 1 {
		t.Fatal("relu trop tôt")
	}
	a.TachesMinute(t.Context(), maintenant.Add(7*time.Hour))
	if !attendre(2) {
		t.Fatalf("pas relu après 6 heures : %d lectures", lectures.Load())
	}
	time.Sleep(100 * time.Millisecond) // fin de la tâche de fond

	// Un lien qui n'est pas un agenda : erreur notée, anciens événements gardés.
	marie.Get("/agenda/abonnements")
	_, page = marie.Post("/agenda/abonnements", map[string]string{"nom": "Faux", "url": srv.URL + "/vide"})
	if !strings.Contains(page, "ce n&#39;est pas un agenda .ics") {
		t.Fatalf("erreur non dite :\n%s", page)
	}

	// Retirer l'agenda retire ses événements.
	marie.Get("/agenda/abonnements")
	marie.Post("/agenda/abonnements/"+strconv.FormatInt(ab[0].ID, 10)+"/supprimer", nil)
	if code, _ := marie.Get("/agenda/" + id); code != http.StatusNotFound {
		t.Fatalf("événement resté après le retrait : %d", code)
	}
}
