// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestPeriode(t *testing.T) {
	m := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, x := range [][3]string{
		{"2026-12-12", "2026-12-12", "Samedi 12 décembre"},
		{"2026-12-12", "2026-12-15", "Du 12 au 15 décembre"},
		{"2026-12-30", "2027-01-02", "Du 30 décembre au 2 janvier 2027"},
	} {
		if p := appli.Periode(x[0], x[1], m); p != x[2] {
			t.Errorf("%s %s : %q", x[0], x[1], p)
		}
	}
}

func TestAbsences(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/absences")
	for nom, m := range map[string]map[string]string{
		"sans date": {"membre": "2"}, "à l'envers": {"membre": "2", "du": cle(5), "au": cle(3)}, "finie": {"membre": "2", "du": cle(-5), "au": cle(-1)},
		"trop longue": {"membre": "2", "du": cle(0), "au": cle(500)}, "inconnu": {"membre": "99", "du": cle(0)},
	} {
		if code, _ := marie.Post("/agenda/absences", m); code != http.StatusBadRequest {
			t.Errorf("%s acceptée : %d", nom, code)
		}
	}
	if code, p := marie.Post("/agenda/absences", map[string]string{"membre": "1", "du": cle(0), "au": cle(3), "motif": "déplacement"}); code != 200 || !strings.Contains(p, "déplacement") {
		t.Fatalf("noter : %d", code)
	}
	// Un enfant : la sienne seulement.
	lea.Get("/agenda/absences")
	if code, _ := lea.Post("/agenda/absences", map[string]string{"membre": "1", "du": cle(1)}); code != http.StatusForbidden {
		t.Fatalf("absence de Marie par Léa : %d", code)
	}
	if code, _ := lea.Post("/agenda/absences/1/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("retirer celle de Marie par Léa : %d", code)
	}
	if code, _ := lea.Post("/agenda/absences", map[string]string{"du": cle(1), "motif": "chez Mamie"}); code != 200 {
		t.Fatalf("la sienne : %d", code)
	}
	if _, p := lea.Get("/"); !strings.Contains(p, "🧳 sans Marie") || strings.Contains(p, "🧳 sans Léa") {
		t.Fatal("à côté de la date de l'accueil")
	}
	if _, p := lea.Get("/agenda?vue=mois&jour=" + cle(0)); !strings.Contains(p, "🧳 sans Marie") {
		t.Fatal("vue mois")
	}
	if code, _ := lea.Post("/agenda/absences/2/supprimer", nil); code != 200 {
		t.Fatal("Léa retire la sienne")
	}
	if n, _ := a.Q.CompterAbsences(t.Context(), donnees.CompterAbsencesParams{FamilleID: 1, Au: cle(0)}); n != 1 {
		t.Fatalf("absences restantes : %d", n)
	}
}

// « Qui emmène cette fois ? » : une seule fois change (agenda, rappel, résumé
// du soir) ; elle suit l'événement si l'heure change, et le conducteur qui
// quitte la famille n'emmène plus.
func TestConducteurUneFois(t *testing.T) {
	var m *Module
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); m = &Module{a: a} })
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	paul := essai.Parent(t, srv, marie, "Paul")
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	jour := func(j int) string {
		t.Helper()
		_, p := marie.Get("/agenda?date=" + cle(j))
		return jourDe(t, p, appli.TitreJour(d0.AddDate(0, 0, j)))
	}
	marie.Get("/agenda/nouveau")
	ev := map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "heure_fin": "18:00", "repetition": "semaine", "conducteur": "3", "rappel_avant": "15min"}
	if code, _ := marie.Post("/agenda", ev); code != 200 {
		t.Fatal("créer")
	}
	poser := func(n *essai.Navigateur, j int, qui string) int {
		t.Helper()
		code, _ := n.Post("/agenda/1/conducteur", map[string]string{"jour": cle(j), "conducteur": qui})
		return code
	}
	if _, p := marie.Get("/agenda/1?jour=" + cle(7)); !strings.Contains(p, "Qui emmène cette fois ?") {
		t.Fatal("formulaire absent")
	}
	if poser(marie, 8, "1") != http.StatusBadRequest || poser(marie, 7, "2") != http.StatusBadRequest || poser(marie, 7, "x") != http.StatusBadRequest {
		t.Fatal("jour ou personne invalide accepté")
	}
	if poser(lea, 7, "1") != http.StatusForbidden {
		t.Fatal("Léa ne peut pas changer le conducteur")
	}
	if poser(marie, 7, "1") != 200 {
		t.Fatal("poser")
	}
	if s := jour(7); !strings.Contains(s, "Marie emmène cette fois") || strings.Contains(s, "modifié cette fois") {
		t.Fatalf("cette fois :\n%s", s)
	}
	for _, j := range []int{0, 14} {
		if s := jour(j); !strings.Contains(s, "Paul emmène") || strings.Contains(s, "Marie emmène") {
			t.Fatalf("les autres fois ne changent pas (%d) :\n%s", j, s)
		}
	}
	// Rappel juste avant : c'est Marie qui a « c'est toi qui emmènes ».
	avant := d0.AddDate(0, 0, 7).Add(16*time.Hour + 46*time.Minute)
	if l := m.rappelsAvantDus(t.Context(), avant); len(l) != 1 || l[0].conducteur != 1 || !strings.HasSuffix(l[0].texte, "🚗 Marie") {
		t.Fatalf("rappel : %+v", l)
	}
	soir := func(id int64, j int) string {
		t.Helper()
		f, _ := a.Q.FamilleParID(t.Context(), 1)
		mb, _ := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: id, FamilleID: 1})
		l, err := m.demain(t.Context(), a.NouveauContexte(mb, f, "", nil), d0.AddDate(0, 0, j), d0.AddDate(0, 0, j+1))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(l, "|")
	}
	if s := soir(1, 7); s != "🗓️ 17 h 00 · Judo · 🚗 tu emmènes" {
		t.Fatalf("soir de Marie : %q", s)
	}
	if s := soir(3, 7); s != "🗓️ 17 h 00 · Judo · 🚗 Marie" {
		t.Fatalf("soir de Paul : %q", s)
	}
	// L'heure change pour toutes les fois : cette fois suit, avec Marie.
	ev["heure_debut"], ev["heure_fin"] = "18:30", "19:30"
	marie.Post("/agenda/1", ev)
	if s := jour(7); !strings.Contains(s, "18:30") || !strings.Contains(s, "Marie emmène cette fois") {
		t.Fatalf("après le changement d'heure :\n%s", s)
	}
	// Personne ; puis Paul : comme les autres fois, plus rien en base.
	poser(marie, 7, "0")
	if s := jour(7); !strings.Contains(s, "personne n") || strings.Contains(s, "Paul emmène") {
		t.Fatalf("personne :\n%s", s)
	}
	lignes := func() (n int) {
		a.DB.QueryRow("SELECT count(*) FROM evenements_conducteurs").Scan(&n)
		return n
	}
	poser(marie, 7, "3")
	if lignes() != 0 || strings.Contains(jour(7), "cette fois") {
		t.Fatal("comme les autres fois : rien à retenir")
	}
	// À la corbeille puis remis : la fois garde son conducteur.
	poser(marie, 7, "1")
	marie.Post("/agenda/1/supprimer", nil)
	if lignes() != 0 {
		t.Fatal("ligne orpheline")
	}
	_, p := marie.Get("/corbeille")
	marie.Post("/corbeille/1/remettre", map[string]string{"le": essai.Trouver(t, p, `name="le" value="(\d+)"`)})
	if s := jour(7); !strings.Contains(s, "Marie emmène cette fois") {
		t.Fatalf("après la remise :\n%s", s)
	}
	// Plus de répétition : effacé. Et un conducteur parti n'emmène plus.
	poser(marie, 7, "0")
	ev["conducteur"] = "1"
	marie.Post("/agenda/1", ev)
	poser(marie, 14, "3")
	if s := jour(14); !strings.Contains(s, "Paul emmène cette fois") {
		t.Fatalf("Paul une fois :\n%s", s)
	}
	_ = paul
	marie.Get("/famille")
	marie.Post("/famille/membres/3/retirer", nil)
	if s := jour(14); !strings.Contains(s, "Marie emmène") {
		t.Fatalf("Paul parti :\n%s", s)
	}
	ev["repetition"] = ""
	marie.Post("/agenda/1", ev)
	if lignes() != 0 {
		t.Fatal("plus de répétition : les conducteurs des fois partent")
	}
}
