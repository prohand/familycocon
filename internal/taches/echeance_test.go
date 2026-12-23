// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// section : le HTML entre le titre d'un bloc de la liste et le suivant.
func section(page, titre string) string {
	i := strings.Index(page, ">"+titre+"</h2>")
	if i < 0 {
		return ""
	}
	page = page[i+len(titre):]
	if j := strings.Index(page, "</section>"); j >= 0 {
		page = page[:j]
	}
	return page
}

func jourEssai(n int) string { return repetition.CleJour(essai.Maintenant().AddDate(0, 0, n)) }

func idTache(t *testing.T, a *appli.App, titre string) int64 {
	t.Helper()
	var id int64
	if err := a.DB.QueryRow("SELECT id FROM taches WHERE titre = ? ORDER BY id DESC", titre).Scan(&id); err != nil {
		t.Fatalf("tâche %q : %v", titre, err)
	}
	return id
}

// Date sans heure, retard, tâche importante en tête.
func TestRetardEtImportant(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	for titre, date := range map[string]string{"Assurance": jourEssai(-3), "Passeport": jourEssai(5), "Colis": jourEssai(0)} {
		if code, _ := marie.Post("/taches", map[string]string{"titre": titre, "repetition": "unique", "date_rappel": date}); code != 200 {
			t.Fatalf("%s : %d", titre, code)
		}
	}
	marie.Post("/taches", map[string]string{"titre": "Urgence", "repetition": "unique", "important": "1"})
	_, page := marie.Get("/taches")
	if s := section(page, "En retard"); !strings.Contains(s, "Assurance") || strings.Contains(s, "Colis") {
		t.Fatalf("en retard :\n%s", s)
	}
	auj := section(page, "Aujourd'hui")
	if !strings.Contains(auj, "Colis") || strings.Contains(auj, "Passeport") || strings.Index(auj, "Urgence") > strings.Index(auj, "Colis") {
		t.Fatalf("aujourd'hui (importante d'abord) :\n%s", auj)
	}
	if s := section(page, "Les autres jours"); !strings.Contains(s, "Passeport") {
		t.Fatal("tâche datée absente des autres jours")
	}
	// Accueil : le retard d'abord, et dit.
	if _, page = marie.Get("/"); !strings.Contains(page, "En retard") || strings.Index(page, "Assurance") > strings.Index(page, "Urgence") {
		t.Fatal("accueil : retard absent ou pas en premier")
	}
	// Cochée : plus en retard.
	marie.Htmx = true
	_, page = marie.Post("/taches/"+strconv.FormatInt(idTache(t, a, "Assurance"), 10)+"/faire", map[string]string{"pour": "0"})
	if strings.Contains(page, "En retard") {
		t.Fatal("encore en retard une fois faite")
	}
}

// Reporter : une tâche « une fois » change de date ; droits ; choix refusés.
func TestReporter(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Assurance", "repetition": "unique", "date_rappel": jourEssai(-3), "rappel": "08:00"})
	marie.Post("/taches", map[string]string{"titre": "Vaisselle", "repetition": "jour"})
	id := idTache(t, a, "Assurance")
	adresse := func(id int64) string { return "/taches/" + strconv.FormatInt(id, 10) + "/reporter" }
	lea.Get("/taches")
	lea.Htmx, marie.Htmx = true, true
	if code, _ := lea.Post(adresse(id), map[string]string{"quand": "demain"}); code != 403 {
		t.Fatalf("report par un enfant : %d", code)
	}
	code, page := marie.Post(adresse(id), map[string]string{"quand": "demain"})
	if code != 200 || strings.Contains(page, "En retard") || !strings.Contains(section(page, "Les autres jours"), "Assurance") {
		t.Fatalf("report à demain : %d\n%s", code, page)
	}
	x, _ := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
	if x.DateRappel != jourEssai(1) || x.Rappel != "08:00" {
		t.Fatalf("report : %q %q", x.DateRappel, x.Rappel)
	}
	// Avancée à aujourd'hui.
	if code, page = marie.Post(adresse(id), map[string]string{"quand": "aujourdhui"}); code != 200 || !strings.Contains(section(page, "Aujourd'hui"), "Assurance") {
		t.Fatalf("avancée : %d", code)
	}
	// Chaque jour : demain n'a pas de sens ; n'importe quoi non plus.
	v := idTache(t, a, "Vaisselle")
	for _, q := range []string{"demain", "weekend", "lundi", "", "n'importe"} {
		if code, _ := marie.Post(adresse(v), map[string]string{"quand": q}); code != 400 {
			t.Fatalf("vaisselle reportée à %q : %d", q, code)
		}
	}
	marie.Post("/taches/"+strconv.FormatInt(id, 10)+"/faire", nil)
	if code, _ := marie.Post(adresse(id), map[string]string{"quand": "demain"}); code != 400 {
		t.Fatalf("report d'une tâche faite : %d", code)
	}
}

// La fois en cours : règles datées, « après la dernière fois », report.
func TestPassage(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	j := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02", s, paris)
		if err != nil {
			t.Fatal(err)
		}
		return x.Add(12 * time.Hour)
	}
	cas := []struct {
		nom    string
		t      donnees.Tache
		quand  string
		d      derniere
		attend passage
		retard bool
	}{
		{"une fois, sans date", donnees.Tache{}, "2026-12-21", derniere{}, passage{Cle: "unique", AFaire: true}, false},
		{"une fois, passée", donnees.Tache{DateRappel: "2026-12-20"}, "2026-12-21", derniere{}, passage{Cle: "unique", AFaire: true, Jour: "2026-12-20"}, true},
		{"le 15, en retard", donnees.Tache{Repetition: "lemois:15:2026-12-01"}, "2026-12-21", derniere{},
			passage{Cle: "l2026-12-15", AFaire: true, Jour: "2026-12-15", Numero: 2026*12 + 12}, true},
		{"le 15, pas commencée", donnees.Tache{Repetition: "lemois:15:2026-12-21"}, "2026-12-21", derniere{},
			passage{Cle: "l2027-01-15", AFaire: true, AVenir: true, Jour: "2027-01-15", Numero: 2027*12 + 1}, false},
		{"après, jamais faite", donnees.Tache{Repetition: "apres:3m:2026-12-21"}, "2026-12-21", derniere{},
			passage{Cle: "a0", AFaire: true, Jour: "2026-12-21"}, false},
		{"après, faite aujourd'hui", donnees.Tache{Repetition: "apres:3m:2026-12-01"}, "2026-12-21", derniere{1, "2026-12-21", "a0"},
			passage{Cle: "a0", AFaire: true, Jour: "2026-12-21"}, false},
		{"après, faite hier", donnees.Tache{Repetition: "apres:3m:2026-12-01"}, "2026-12-22", derniere{1, "2026-12-21", "a0"},
			passage{Cle: "a1", AFaire: true, AVenir: true, Jour: "2027-03-21", Numero: 1}, false},
		{"après, trois mois plus tard", donnees.Tache{Repetition: "apres:3m:2026-12-01"}, "2027-03-25", derniere{1, "2026-12-21", "a0"},
			passage{Cle: "a1", AFaire: true, Jour: "2027-03-21", Numero: 1}, true},
		// Lundi 21 reporté à mardi (règle : lundi et vendredi).
		{"lundi reporté, le jour même", donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, "2026-12-21", derniere{},
			passage{Cle: "2026-12-21", AFaire: true, AVenir: true, Jour: "2026-12-22", Reporte: true}, false},
		{"lundi reporté, mardi", donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, "2026-12-22", derniere{},
			passage{Cle: "2026-12-21", AFaire: true, Jour: "2026-12-22", Reporte: true}, false},
		{"lundi reporté, jeudi : en retard", donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, "2026-12-24", derniere{},
			passage{Cle: "2026-12-21", AFaire: true, Jour: "2026-12-22", Reporte: true}, true},
		{"vendredi : la fois suivante gagne", donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, "2026-12-25", derniere{},
			passage{Cle: "2026-12-25", AFaire: true}, false},
		{"samedi : l'ancien report est oublié", donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, "2026-12-26", derniere{},
			passage{Cle: "2026-12-26"}, false},
		{"semaine suivante : report oublié", donnees.Tache{Repetition: "semaine", ReporteCle: "s2026-12-21", ReporteAu: "2026-12-26"}, "2026-12-28", derniere{},
			passage{Cle: "s2026-12-28", AFaire: true}, false},
	}
	for _, x := range cas {
		regle := repetition.Lire(x.t.Repetition)
		p := passageDuJour(x.t, regle, j(x.quand), x.d)
		if !regle.Datee() {
			p.Numero = 0 // vérifié par TestPasserTour
		}
		if p != x.attend || p.enRetard(j(x.quand)) != x.retard {
			t.Errorf("%s : %+v (retard %v)\nattendu %+v", x.nom, p, p.enRetard(j(x.quand)), x.attend)
		}
	}
	// Le tour de rôle d'une fois reportée reste celui de son jour.
	r := repetition.Lire("jours:1,5")
	p := passageDuJour(donnees.Tache{Repetition: "jours:1,5", ReporteCle: "2026-12-21", ReporteAu: "2026-12-22"}, r, j("2026-12-22"), derniere{})
	if p.Numero != r.Numero(j("2026-12-21")) {
		t.Errorf("numéro d'une fois reportée : %d", p.Numero)
	}
}

func TestChoixReports(t *testing.T) {
	cles := func(regle string, quand time.Time) string {
		r := repetition.Lire(regle)
		var l []string
		for _, x := range choixReports(r, passageDuJour(donnees.Tache{Repetition: regle}, r, quand, derniere{}), quand) {
			l = append(l, x.Cle)
		}
		return strings.Join(l, ",")
	}
	a := func(jour, h int) time.Time { return time.Date(2026, 12, jour, h, 0, 0, 0, time.UTC) } // le 21 : lundi
	for _, x := range []struct {
		regle  string
		quand  time.Time
		attend string
	}{
		{"", a(21, 10), "soir,demain,weekend"},
		{"", a(21, 19), "demain,weekend"},
		{"", a(25, 10), "soir,demain,lundi"},
		{"", a(26, 10), "soir,demain,lundi"},
		{"", a(27, 10), "soir,demain"},
		{"jour", a(21, 10), "soir"},
		{"semaine", a(21, 10), "soir,demain,weekend"},
		{"semaine", a(27, 10), "soir"}, // dimanche : elle revient lundi
		{"jours:1,5", a(21, 10), "soir,demain"},
		{"jours:2", a(21, 10), ""}, // pas prévue aujourd'hui
	} {
		if got := cles(x.regle, x.quand); got != x.attend {
			t.Errorf("%q le %s : %q, attendu %q", x.regle, x.quand.Format("2/1 15h"), got, x.attend)
		}
	}
}

// Rappels : jour prévu des règles datées, « Ce soir ».
func TestRappelDateEtSoir(t *testing.T) {
	a := func(jour, h, m int) time.Time { return time.Date(2026, 12, jour, h, m, 0, 0, time.UTC) }
	for _, x := range []struct {
		nom   string
		t     donnees.Tache
		quand time.Time
		du    bool
	}{
		{"le 15, le 15", donnees.Tache{Repetition: "lemois:15:2026-12-01", Rappel: "18:00"}, a(15, 18, 0), true},
		{"le 15, le 16", donnees.Tache{Repetition: "lemois:15:2026-12-01", Rappel: "18:00"}, a(16, 18, 0), false},
		{"ce soir, 19 h", donnees.Tache{Repetition: "jour", ReporteCle: "2026-12-21", ReporteAu: "2026-12-21", ReporteHeure: "19:00"}, a(21, 19, 1), true},
		{"ce soir, plus à 8 h", donnees.Tache{Repetition: "jour", Rappel: "08:00", ReporteCle: "2026-12-21", ReporteAu: "2026-12-21", ReporteHeure: "19:00"}, a(21, 8, 0), false},
		{"le lendemain, 8 h", donnees.Tache{Repetition: "jour", Rappel: "08:00", ReporteCle: "2026-12-21", ReporteAu: "2026-12-21", ReporteHeure: "19:00"}, a(22, 8, 0), true},
		{"le lendemain, pas à 19 h", donnees.Tache{Repetition: "jour", ReporteCle: "2026-12-21", ReporteAu: "2026-12-21", ReporteHeure: "19:00"}, a(22, 19, 0), false},
		{"semaine reportée, lundi", donnees.Tache{Repetition: "semaine", Rappel: "18:00", ReporteCle: "s2026-12-21", ReporteAu: "2026-12-23"}, a(21, 18, 0), false},
		{"semaine reportée, mercredi", donnees.Tache{Repetition: "semaine", Rappel: "18:00", ReporteCle: "s2026-12-21", ReporteAu: "2026-12-23"}, a(23, 18, 0), true},
	} {
		if _, du := rappelDu(x.t, x.quand, derniere{}); du != x.du {
			t.Errorf("%s : %v", x.nom, du)
		}
	}
}

// « 3 jours après la dernière fois », de bout en bout : cochée, elle passe à
// la fois suivante le lendemain ; décochée, elle redevient à faire.
func TestApresLaDerniereFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	if code, _ := marie.Post("/taches", map[string]string{"titre": "Filtre", "repetition": "apres", "apres_n": "3", "apres_unite": "j"}); code != 200 {
		t.Fatalf("création : %d", code)
	}
	id := idTache(t, a, "Filtre")
	base := "/taches/" + strconv.FormatInt(id, 10)
	marie.Htmx = true
	if _, page := marie.Post(base+"/faire", nil); !strings.Contains(section(page, "Aujourd'hui"), "par Marie") {
		t.Fatal("pas cochée")
	}
	marie.Post(base+"/faire", nil) // deux fois : une seule ligne
	var n int
	_ = a.DB.QueryRow("SELECT count(*) FROM taches_faites WHERE tache_id = ?", id).Scan(&n)
	if n != 1 {
		t.Fatalf("%d lignes pour une seule fois", n)
	}
	if _, page := marie.Post(base+"/defaire", nil); !strings.Contains(section(page, "Aujourd'hui"), base+"/faire") {
		t.Fatal("décochage sans effet")
	}
	marie.Post(base+"/faire", nil)
	// Le lendemain (la coche est vieillie d'un jour) : prévue dans 2 jours.
	if _, err := a.DB.ExecContext(context.Background(), "UPDATE taches_faites SET fait_le = fait_le - 86400 WHERE tache_id = ?", id); err != nil {
		t.Fatal(err)
	}
	_, page := marie.Get("/taches/contenu")
	if s := section(page, "Les autres jours"); !strings.Contains(s, "Filtre") || !strings.Contains(s, "3 jours après la dernière fois") {
		t.Fatalf("fois suivante absente :\n%s", page)
	}
	// Quatre jours de plus : en retard (le premier jour, « pas avant », recule aussi).
	_, _ = a.DB.ExecContext(context.Background(), "UPDATE taches SET repetition = ? WHERE id = ?", "apres:3j:"+jourEssai(-10), id)
	_, _ = a.DB.ExecContext(context.Background(), "UPDATE taches_faites SET fait_le = fait_le - 345600 WHERE tache_id = ?", id)
	if _, page = marie.Get("/taches/contenu"); !strings.Contains(section(page, "En retard"), "Filtre") {
		t.Fatal("retard absent")
	}
}

// Le 1er du mois faite il y a quelques jours : plus cochée, prochaine fois
// montrée ; et le jour du mois dans l'agenda.
func TestRegleDateeDejaFaite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Loyer", "repetition": "tous", "tous_n": "10", "tous_unite": "j", "a_partir": jourEssai(-2)})
	id := idTache(t, a, "Loyer")
	marie.Htmx = true
	_, page := marie.Get("/taches/contenu")
	if !strings.Contains(section(page, "En retard"), "Loyer") {
		t.Fatal("pas en retard")
	}
	marie.Post("/taches/"+strconv.FormatInt(id, 10)+"/faire", nil)
	_, _ = a.DB.ExecContext(context.Background(), "UPDATE taches_faites SET fait_le = fait_le - 86400 WHERE tache_id = ?", id)
	_, page = marie.Get("/taches/contenu")
	if s := section(page, "Les autres jours"); !strings.Contains(s, "Loyer") || strings.Contains(s, "/faire") {
		t.Fatalf("prochaine fois :\n%s", s)
	}
	m := &Module{a: a}
	fam, _ := a.Q.FamilleParID(t.Context(), 1)
	mb, _ := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: 1, FamilleID: 1})
	c := a.NouveauContexte(mb, fam, "", nil)
	auj := c.Maintenant()
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, c.Lieu)
	l, err := m.calendrier(t.Context(), c, debut, debut.AddDate(0, 0, 25))
	if err != nil || len(l) != 2 || l[0].Jour != jourEssai(8) || l[1].Jour != jourEssai(18) || l[0].Faite {
		t.Fatalf("agenda : %+v %v", l, err)
	}
}

// Report d'une tâche qui revient : dans l'agenda, le jour du report
// remplace celui d'origine.
func TestReportDansAgenda(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	n := repetition.NumeroJour(essai.Maintenant())
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Linge", "repetition": "jours", "jour" + strconv.Itoa(n): "1"})
	id := idTache(t, a, "Linge")
	marie.Htmx = true
	if code, _ := marie.Post("/taches/"+strconv.FormatInt(id, 10)+"/reporter", map[string]string{"quand": "demain"}); code != 200 {
		t.Fatalf("report : %d", code)
	}
	m := &Module{a: a}
	fam, _ := a.Q.FamilleParID(t.Context(), 1)
	mb, _ := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: 1, FamilleID: 1})
	c := a.NouveauContexte(mb, fam, "", nil)
	auj := c.Maintenant()
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, c.Lieu)
	l, err := m.calendrier(t.Context(), c, debut, debut.AddDate(0, 0, 8))
	if err != nil || len(l) != 2 || l[0].Jour != jourEssai(1) || l[1].Jour != jourEssai(7) {
		t.Fatalf("agenda : %+v %v", l, err)
	}
	// Titre changé : le report reste ; répétition changée : il est oublié.
	marie.Htmx = false
	base := "/taches/" + strconv.FormatInt(id, 10)
	marie.Post(base, map[string]string{"titre": "Le linge", "repetition": "jours", "jour" + strconv.Itoa(n): "1"})
	x, _ := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
	if x.ReporteAu != jourEssai(1) {
		t.Fatalf("report perdu : %+v", x)
	}
	marie.Post(base, map[string]string{"titre": "Le linge", "repetition": "semaine"})
	if x, _ = a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1}); x.ReporteAu != "" {
		t.Fatalf("report gardé : %+v", x)
	}
}

// Sous-tâches : écrites, cochées, gardées quand la liste change.
func TestSousTaches(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Valise", "repetition": "jour", "etapes": "- Maillots\r\n\r\nBrosses à dents\n<b>Doudou</b>"})
	id := strconv.FormatInt(idTache(t, a, "Valise"), 10)
	lea.Get("/taches")
	lea.Htmx = true
	_, page := lea.Get("/taches/contenu")
	if !strings.Contains(page, "0/3") || !strings.Contains(page, "&lt;b&gt;Doudou") {
		t.Fatalf("sous-tâches absentes ou pas échappées :\n%s", page)
	}
	re := regexp.MustCompile(`/taches/` + id + `/etapes/(\d+)"`)
	premiere := re.FindStringSubmatch(page)[1]
	code, page := lea.Post("/taches/"+id+"/etapes/"+premiere, map[string]string{"cochee": "1"})
	if code != 200 || !strings.Contains(page, "1/3") {
		t.Fatalf("coche : %d", code)
	}
	if code, _ := lea.Post("/taches/"+id+"/etapes/99999", map[string]string{"cochee": "1"}); code != 404 {
		t.Fatalf("sous-tâche inconnue : %d", code)
	}
	// Liste modifiée : « Maillots » reste cochée.
	marie.Post("/taches/"+id, map[string]string{"titre": "Valise", "repetition": "jour", "etapes": "Chargeur\nMaillots"})
	if _, page = lea.Get("/taches/contenu"); !strings.Contains(page, "1/2") {
		t.Fatal("coche perdue en changeant la liste")
	}
	// Le lendemain, tout est de nouveau à faire.
	if l, n := etapesDe([]donnees.TachesEtape{{Texte: "Maillots", Cochee: jourEssai(-1)}}, jourEssai(0)); n != 0 || l[0].Cochee {
		t.Fatal("sous-tâche encore cochée le lendemain")
	}
	// Tâche privée de Marie : Léa n'y touche pas.
	marie.Post("/taches", map[string]string{"titre": "Cadeaux", "repetition": "unique", "visibilite": "privee", "etapes": "Vélo"})
	prive := strconv.FormatInt(idTache(t, a, "Cadeaux"), 10)
	if code, _ := lea.Post("/taches/"+prive+"/etapes/1", map[string]string{"cochee": "1"}); code != 404 {
		t.Fatalf("tâche privée : %d", code)
	}
	if _, page = lea.Get("/taches/minuteur?tache=" + prive); strings.Contains(page, "Cadeaux") {
		t.Fatal("minuteur : titre d'une tâche privée montré")
	}
	if code, _ := marie.PostValeurs("/taches", url.Values{"titre": {"Trop"}, "repetition": {"jour"}, "etapes": {strings.Repeat("x\n", 31)}}); code != 400 {
		t.Fatalf("31 sous-tâches acceptées : %d", code)
	}
}

// Ajout rapide : le texte compris est écrit dans la tâche et redit.
func TestAjoutRapideCompris(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches")
	marie.Htmx = true
	code, _ := marie.Post("/taches/rapide", map[string]string{"titre": "Poubelles demain 18h Léa !!"})
	if code != 200 || !strings.Contains(marie.EnTetes.Get("HX-Trigger"), "demain") {
		t.Fatalf("ajout : %d %q", code, marie.EnTetes.Get("HX-Trigger"))
	}
	x, _ := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: idTache(t, a, "Poubelles"), FamilleID: 1})
	if x.DateRappel != jourEssai(1) || x.Rappel != "18:00" || x.AssigneA.Int64 != 2 || x.Important != 1 || x.Emoji != "🗑️" {
		t.Fatalf("tâche : %+v", x)
	}
}

// « Les autres jours » : par proximité ; ce qui est dans plus de 30 jours
// est replié. Un seul groupe : rien n'est replié.
func TestGrouperJours(t *testing.T) {
	maintenant := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	l := func(jours ...string) (out []ligneTache) {
		for _, j := range jours {
			out = append(out, ligneTache{Jour: j})
		}
		return out
	}
	g := grouperJours(l("2027-05-01", "2026-12-30", "", "2026-12-31", "2027-01-22", "2027-01-23", "2026-12-24"), maintenant)
	var recu []string
	for _, x := range g {
		s := x.Titre + ":"
		for _, y := range x.L {
			s += " " + y.Jour
		}
		recu = append(recu, s)
	}
	attendu := []string{"Certains jours: ", "7 prochains jours: 2026-12-24 2026-12-30", "30 prochains jours: 2026-12-31 2027-01-22", "Plus tard: 2027-01-23 2027-05-01"}
	if !slices.Equal(recu, attendu) || !g[3].Loin || g[2].Loin {
		t.Fatalf("reçu %q", recu)
	}
	if g = grouperJours(l("2027-05-01"), maintenant); len(g) != 1 || g[0].Loin {
		t.Fatalf("un seul groupe replié : %+v", g)
	}
	if g = grouperJours(nil, maintenant); len(g) != 0 {
		t.Fatalf("groupes vides : %+v", g)
	}
}
