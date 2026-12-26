// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// niemeFois (calcul direct) donne la même date que les répétitions déroulées.
func TestNiemeFois(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	d := time.Date(2026, 12, 21, 18, 30, 0, 0, paris) // un lundi
	for _, rep := range []string{"jour", "jours:1", "jours:2,4", "jours:1,3,7", "semaine", "2semaines", "mois", "2mois", "trimestre", "semestre", "mois-rang", "an"} {
		e := donnees.Evenement{Debut: d.Unix(), Fin: d.Unix() + 60, Repetition: rep}
		l := deplier(e, paris, d, d.AddDate(8, 0, 0))
		for n := 1; n <= min(8, len(l)); n++ {
			if got := niemeFois(rep, d, n, paris); !got.Equal(l[n-1][0]) {
				t.Errorf("%s, fois %d : %v, attendu %v", rep, n, got, l[n-1][0])
			}
		}
	}
}

// Un fichier piégé est lu vite : des milliers de règles « COUNT=5000 », et
// une seule ligne repliée des centaines de milliers de fois.
func TestICSFichierPiege(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	auj := time.Date(2026, 12, 21, 0, 0, 0, 0, paris)
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	for range 5000 {
		b.WriteString("BEGIN:VEVENT\r\nDTSTART:20261221T080000Z\r\nRRULE:FREQ=DAILY;COUNT=5000\r\nEND:VEVENT\r\n")
	}
	b.WriteString("BEGIN:VEVENT\r\nDTSTART:20261221T080000Z\r\nDESCRIPTION:x\r\n" + strings.Repeat(" y\r\n", 300_000) + "END:VEVENT\r\nEND:VCALENDAR\r\n")
	debut := time.Now()
	evts, err := lireICS(strings.NewReader(b.String()), paris, auj, auj.AddDate(1, 0, 0))
	if err != nil || len(evts) != icsMaxEvenements {
		t.Fatalf("%d événements, %v", len(evts), err)
	}
	if d := time.Since(debut); d > 20*time.Second {
		t.Fatalf("lecture trop lente : %v", d)
	}
}

// Règles d'un autre fuseau, et jours qui n'existent pas chaque mois.
func TestICSFuseauEtFinDeMois(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	auj := time.Date(2026, 12, 1, 0, 0, 0, 0, paris)
	lire := func(corps string) evtExterne {
		t.Helper()
		l, err := lireICS(strings.NewReader("BEGIN:VEVENT\n"+corps+"\nEND:VEVENT\n"), paris, auj, auj.AddDate(2, 0, 0))
		if err != nil || len(l) != 1 {
			t.Fatalf("%q : %d événements, %v", corps, len(l), err)
		}
		return l[0]
	}
	// Lundi 20 h à New York : mardi 2 h à Paris, chaque mardi.
	if e := lire("DTSTART;TZID=America/New_York:20270104T200000\nRRULE:FREQ=WEEKLY;BYDAY=MO"); e.Repetition != "semaine" || e.Debut.Weekday() != time.Tuesday {
		t.Errorf("lundi à New York : %q %v", e.Repetition, e.Debut)
	}
	if e := lire("DTSTART;TZID=America/New_York:20270104T200000\nRRULE:FREQ=WEEKLY;BYDAY=MO,SU"); e.Repetition != "jours:1,2" {
		t.Errorf("lundi et dimanche à New York : %q", e.Repetition)
	}
	for corps, attendu := range map[string]string{
		"DTSTART;VALUE=DATE:20270131\nRRULE:FREQ=MONTHLY": "", // pas « le dernier jour du mois »
		"DTSTART;VALUE=DATE:20270128\nRRULE:FREQ=MONTHLY": "mois",
		"DTSTART;VALUE=DATE:20280229\nRRULE:FREQ=YEARLY":  "",
	} {
		if e := lire(corps); e.Repetition != attendu {
			t.Errorf("%q : %q, attendu %q", corps, e.Repetition, attendu)
		}
	}
}

// Du samedi 18 h au dimanche 18 h : toujours 18 h, même la nuit où l'heure change.
func TestFinHeureChangee(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	d := time.Date(2027, 3, 20, 18, 0, 0, 0, paris)
	e := donnees.Evenement{Debut: d.Unix(), Fin: d.AddDate(0, 0, 1).Unix(), Repetition: "semaine"}
	l := deplier(e, paris, time.Date(2027, 3, 27, 0, 0, 0, 0, paris), time.Date(2027, 3, 28, 0, 0, 0, 0, paris))
	if len(l) != 1 || l[0][1].Format("02/01 15:04") != "28/03 18:00" {
		t.Fatalf("fin : %v", l)
	}
}

// Répétition retirée : une ancienne fois annulée ne cache plus l'événement.
func TestRepetitionRetireeApresAnnulation(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/nouveau")
	jour := repetition.CleJour(essai.Maintenant().AddDate(0, 0, 3))
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": jour, "repetition": "semaine"})
	if code, p := marie.Post("/agenda/1/sauter", map[string]string{"jour": jour}); code != http.StatusOK {
		t.Fatalf("annuler une fois : %d\n%s", code, p)
	}
	marie.Post("/agenda/1", map[string]string{"titre": "Judo", "date": jour, "repetition": ""})
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM evenements_exceptions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("anciennes fois annulées gardées : %d %v", n, err)
	}
	if _, p := marie.Get("/agenda?vue=semaine&date=" + jour); !strings.Contains(p, "Judo") {
		t.Fatal("événement caché par une ancienne fois annulée")
	}
}

// Changer « prévenir juste avant » : le rappel déjà parti n'empêche pas le nouveau.
func TestRappelAvantChange(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/nouveau")
	d := essai.Maintenant().AddDate(0, 0, 1)
	champs := map[string]string{"titre": "Train", "date": repetition.CleJour(d), "heure_debut": "10:00", "rappel_avant": "veille"}
	marie.Post("/agenda", champs)
	if _, err := a.DB.Exec(`INSERT INTO evenements_rappels (evenement_id, debut, envoye_le) SELECT id, debut, 1 FROM evenements`); err != nil {
		t.Fatal(err)
	}
	compter := func() (n int) {
		if err := a.DB.QueryRow(`SELECT count(*) FROM evenements_rappels`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	marie.Post("/agenda/1", champs)
	if compter() != 1 {
		t.Fatal("rappel oublié sans changement")
	}
	champs["rappel_avant"] = "15min"
	marie.Post("/agenda/1", champs)
	if compter() != 0 {
		t.Fatal("ancien rappel encore noté")
	}
}

// Changer le fuseau de la famille : une journée entière garde sa date.
func TestChangerFuseauJournee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/nouveau")
	jour := repetition.CleJour(essai.Maintenant().AddDate(0, 0, 5))
	marie.Post("/agenda", map[string]string{"titre": "Vacances", "date": jour})
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/reglages", map[string]string{"nom": "Martin", "fuseau": "America/Martinique", "devise": "EUR"}); code != http.StatusOK {
		t.Fatalf("réglages : %d", code)
	}
	var debut, fin int64
	if err := a.DB.QueryRow(`SELECT debut, fin FROM evenements`).Scan(&debut, &fin); err != nil {
		t.Fatal(err)
	}
	ici, err := time.LoadLocation("America/Martinique")
	if err != nil {
		t.Fatal(err)
	}
	if d, f := time.Unix(debut, 0).In(ici), time.Unix(fin, 0).In(ici); d.Format("2006-01-02 15:04:05") != jour+" 00:00:00" || f.Format("2006-01-02 15:04:05") != jour+" 23:59:59" {
		t.Fatalf("journée du %s devenue %v → %v", jour, d, f)
	}
}

// Un événement à une heure précise garde son instant : s'il change de jour,
// ses fois annulées, modifiées ou avec un autre conducteur suivent, sans se
// marcher dessus ; et le retour au premier fuseau redonne l'état de départ.
func TestChangerFuseauFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	ctx := context.Background()
	martinique, err := time.LoadLocation("America/Martinique")
	if err != nil {
		t.Fatal(err)
	}
	fuseau := func(f string) {
		t.Helper()
		marie.Get("/famille")
		if code, _ := marie.Post("/famille/reglages", map[string]string{"nom": "Martin", "fuseau": f, "devise": "EUR"}); code != http.StatusOK {
			t.Fatalf("réglages : %d", code)
		}
	}
	fuseau("America/Martinique")
	// 20 h en Martinique : 1 h le lendemain à Paris (2 h l'été).
	for id, x := range map[int]struct{ jour, repetition, fin string }{
		1: {"2026-12-28", "jour", "2027-01-10"},
		2: {"2026-12-28", "jours:1,7", ""}, // lundi et dimanche
		3: {"2026-12-31", "mois", "2027-06-30"},
		4: {"2026-12-28", "", ""},
	} {
		d, _ := time.ParseInLocation("2006-01-02 15", x.jour+" 20", martinique)
		if _, err := a.DB.Exec(`INSERT INTO evenements (id, famille_id, titre, debut, fin, repetition, repetition_fin, cree_le) VALUES (?, 1, 'E', ?, ?, ?, ?, 1)`,
			id, d.Unix(), d.Unix()+3600, x.repetition, x.fin); err != nil {
			t.Fatal(err)
		}
	}
	// Des jours qui se suivent (chacun prend la place du suivant), et la fin
	// de février (l'événement du 31 y a lieu le 28).
	if _, err := a.DB.Exec(`INSERT INTO evenements_exceptions (evenement_id, jour) VALUES (1, '2026-12-29'), (1, '2026-12-30'), (1, '2026-12-31'), (2, '2027-01-03'), (3, '2027-02-28');
		INSERT INTO evenements_conducteurs (evenement_id, jour, conducteur_id) VALUES (1, '2026-12-30', 1), (1, '2026-12-31', NULL)`); err != nil {
		t.Fatal(err)
	}
	etat := func() string {
		t.Helper()
		var s string
		if err := a.DB.QueryRow(`SELECT (SELECT group_concat(repetition || ' ' || repetition_fin, ' | ') FROM (SELECT * FROM evenements ORDER BY id)) || char(10) ||
			(SELECT group_concat(evenement_id || ':' || jour, ' ') FROM (SELECT * FROM evenements_exceptions ORDER BY evenement_id, jour)) || char(10) ||
			(SELECT group_concat(jour || ':' || COALESCE(conducteur_id, 0), ' ') FROM (SELECT * FROM evenements_conducteurs ORDER BY jour))`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	instants := func(lieu *time.Location) (out []int64) {
		t.Helper()
		l, err := a.Q.EvenementsARecaler(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		m := &Module{a: a}
		lf, err := m.lesFois(ctx, 1, lieu, time.Unix(1798000000, 0), time.Unix(1806000000, 0), l, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range lf {
			out = append(out, f.evt.ID<<40+f.debut.Unix())
		}
		slices.Sort(out)
		return out
	}
	avant, foisAvant := etat(), instants(martinique)
	fuseau("Europe/Paris")
	if e := etat(); e != "jour 2027-01-11 | jours:1,2  | mois 2027-07-01 |  \n"+
		"1:2026-12-30 1:2026-12-31 1:2027-01-01 2:2027-01-04 3:2027-03-01\n2026-12-31:1 2027-01-01:0" {
		t.Errorf("à Paris :\n%s", e)
	}
	paris, _ := time.LoadLocation("Europe/Paris")
	// Les mêmes fois au même instant (la période s'arrête avant l'heure d'été).
	if l := instants(paris); len(l) == 0 || !slices.Equal(l, foisAvant) {
		t.Errorf("fois à Paris :\n%v\nen Martinique :\n%v", l, foisAvant)
	}
	fuseau("America/Martinique")
	if e := etat(); e != avant {
		t.Errorf("au retour :\n%s\n--- au départ :\n%s", e, avant)
	}
}

// Des milliers d'événements de chaque jour : le fichier du téléphone reste borné.
func TestFluxICalBorne(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1000)
		INSERT INTO evenements (famille_id, titre, debut, fin, repetition, cree_le) SELECT 1, 'E' || i, ?, ?, 'jour', 0 FROM n`,
		time.Now().Unix(), time.Now().Unix()+60); err != nil {
		t.Fatal(err)
	}
	marie.Get("/agenda/calendrier")
	_, page := marie.Post("/agenda/calendrier", nil)
	m := regexp.MustCompile(`/ical/[A-Za-z0-9_-]+\.ics`).FindString(page)
	if m == "" {
		t.Fatalf("lien absent :\n%s", page)
	}
	code, ics := marie.Get(m)
	if n := strings.Count(ics, "BEGIN:VEVENT"); code != http.StatusOK || n != icalMaxFois || !strings.HasSuffix(ics, "END:VCALENDAR\r\n") {
		t.Fatalf("flux : %d, %d événements", code, n)
	}
}
