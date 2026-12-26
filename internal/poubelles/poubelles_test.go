// SPDX-License-Identifier: GPL-3.0-or-later

package poubelles

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func jour(s string) time.Time {
	j, err := time.Parse(formatJour, s)
	if err != nil {
		panic(err)
	}
	return j
}

// Dates vérifiées sur un calendrier. Noël 2026 est un vendredi ; le 1er
// janvier 2027 aussi ; 2026 a 53 semaines.
func TestCollectes(t *testing.T) {
	cas := []struct {
		nom    string
		p      donnees.Poubelle
		du, au string
		veut   string
	}{
		{"chaque jeudi", donnees.Poubelle{Jour: 4, Rythme: semaine}, "2026-12-01", "2026-12-20", "2026-12-03 2026-12-10 2026-12-17"},
		{"semaines paires", donnees.Poubelle{Jour: 3, Rythme: paire}, "2026-12-01", "2027-01-20", "2026-12-09 2026-12-23 2027-01-13"},
		{"semaines impaires", donnees.Poubelle{Jour: 3, Rythme: impaire}, "2026-12-15", "2027-01-20", "2026-12-16 2026-12-30 2027-01-06 2027-01-20"},
		{"quinzaine, sans trou au nouvel an", donnees.Poubelle{Jour: 3, Rythme: quinzaine, Depuis: "2026-12-16"}, "2026-12-15", "2027-01-20", "2026-12-16 2026-12-30 2027-01-13"},
		{"quinzaine, avant la date donnée", donnees.Poubelle{Jour: 3, Rythme: quinzaine, Depuis: "2026-12-16"}, "2026-11-20", "2026-12-10", "2026-12-02"},
		{"1er mardi", donnees.Poubelle{Jour: 2, Rythme: "mois1"}, "2026-12-01", "2027-02-10", "2026-12-01 2027-01-05 2027-02-02"},
		{"dernier jeudi", donnees.Poubelle{Jour: 4, Rythme: "mois5"}, "2026-12-01", "2027-02-01", "2026-12-31 2027-01-28"},
		{"férié : comme d'habitude", donnees.Poubelle{Jour: 5, Rythme: semaine}, "2026-12-24", "2026-12-31", "2026-12-25"},
		{"férié : le lendemain", donnees.Poubelle{Jour: 5, Rythme: semaine, Ferie: "lendemain"}, "2026-12-24", "2026-12-31", "2026-12-26"},
		{"férié : samedi décalé aussi", donnees.Poubelle{Jour: 6, Rythme: semaine, Ferie: "semaine"}, "2026-12-24", "2026-12-31", "2026-12-27"},
		{"férié : jeudi d'avant pas décalé", donnees.Poubelle{Jour: 4, Rythme: semaine, Ferie: "semaine"}, "2026-12-24", "2026-12-31", "2026-12-24"},
		{"férié : annulée", donnees.Poubelle{Jour: 5, Rythme: semaine, Ferie: "annulee"}, "2026-12-24", "2027-01-09", "2027-01-08"},
		{"décalée dans la période", donnees.Poubelle{Jour: 5, Rythme: semaine, Ferie: "lendemain"}, "2026-12-26", "2026-12-27", "2026-12-26"},
	}
	for _, x := range cas {
		au := jour(x.au)
		if strings.HasPrefix(x.nom, "semaines impaires") {
			au = au.AddDate(0, 0, 1)
		}
		if got := strings.Join(collectes(x.p, jour(x.du), au, "france"), " "); got != x.veut {
			t.Errorf("%s : %s, attendu %s", x.nom, got, x.veut)
		}
	}
	// Alsace-Moselle : le 26 décembre est férié aussi ; jamais décalé sur un férié.
	for _, ferie := range []string{"semaine", "lendemain"} {
		p := donnees.Poubelle{Jour: 5, Rythme: semaine, Ferie: ferie}
		if got := collectes(p, jour("2026-12-24"), jour("2026-12-31"), "alsace"); !slices.Equal(got, []string{"2026-12-27"}) {
			t.Errorf("deux fériés de suite (%s) : %v", ferie, got)
		}
	}
	// Mercredi 8 mai 2024, puis jeudi de l'Ascension : vendredi.
	if got := collectes(donnees.Poubelle{Jour: 3, Rythme: semaine, Ferie: "semaine"}, jour("2024-05-06"), jour("2024-05-13"), "france"); !slices.Equal(got, []string{"2024-05-10"}) {
		t.Errorf("8 mai puis Ascension : %v", got)
	}
	// Jours fériés coupés : rien ne bouge.
	if got := collectes(donnees.Poubelle{Jour: 5, Rythme: semaine, Ferie: "lendemain"}, jour("2026-12-24"), jour("2026-12-31"), ""); !slices.Equal(got, []string{"2026-12-25"}) {
		t.Errorf("sans jours fériés : %v", got)
	}
}

func TestPoubelles(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	marie.Get("/poubelles/nouveau")
	lea.Get("/poubelles")
	f, _ := a.Q.FamilleParID(ctx, 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	ici := time.Now().In(lieu)
	demain := ici.AddDate(0, 0, 1)
	num := func(j time.Time) string { return string(rune('0' + numero(j))) }
	bon := func() map[string]string {
		return map[string]string{"nom": "Bac jaune", "emoji": "🟡", "jour": num(demain), "rythme": semaine, "rappel": "19", "membre": "0"}
	}
	for nom, k := range map[string][2]string{"sans nom": {"nom", ""}, "emoji": {"emoji", "<b>"}, "jour": {"jour", "8"}, "rythme": {"rythme", "x"},
		"férié": {"ferie", "x"}, "rappel": {"rappel", "3"}, "membre inconnu": {"membre", "99"}, "quinzaine sans date": {"rythme", quinzaine}} {
		x := bon()
		x[k[0]] = k[1]
		if code, _ := marie.Post("/poubelles", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, _ := lea.Post("/poubelles", bon()); code != http.StatusForbidden {
		t.Errorf("Léa crée un bac : %d", code)
	}
	if code, p := marie.Post("/poubelles", bon()); code != 200 || !strings.Contains(p, "Bac jaune") || !strings.Contains(p, "Demain") || !strings.Contains(p, "chaque "+jours[numero(demain)]) {
		t.Fatalf("création : %d", code)
	}
	verre := bon()
	verre["nom"], verre["emoji"], verre["membre"] = "Verre", "🟢", "2"
	marie.Post("/poubelles", verre)

	// Rappels, la veille : pas avant 19 h, chacun à la bonne personne, une fois.
	m := &Module{a: a}
	a19h := time.Date(ici.Year(), ici.Month(), ici.Day(), 19, 0, 0, 0, lieu)
	bacs := func() []donnees.Poubelle { l, _ := a.Q.PoubellesARappeler(ctx); return l }
	envois := func(q time.Time) map[int64][]passage {
		_, l, err := m.aRappeler(ctx, bacs(), q)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	if l := envois(a19h.Add(-time.Minute)); len(l) != 0 {
		t.Errorf("avant l'heure : %v", l)
	}
	if l := envois(a19h); noms(l[0]) != "🟡 Bac jaune" || noms(l[2]) != "🟢 Verre" {
		t.Errorf("à 19 h : %v", l)
	}
	if l := envois(a19h.Add(time.Minute)); len(l) != 0 {
		t.Errorf("deux fois : %v", l)
	}
	// Déjà sorti : pas de rappel.
	if code, _ := lea.Post("/poubelles/1/sorti", map[string]string{"jour": cle(ici.AddDate(0, 0, 3)), "sorti": "1"}); code != 400 {
		t.Errorf("sorti un autre jour : %d", code)
	}
	if code, p := lea.Post("/poubelles/1/sorti", map[string]string{"jour": cle(demain), "sorti": "1"}); code != 200 || !strings.Contains(p, "sorti par Léa") {
		t.Errorf("sorti : %d", code)
	}
	if _, err := a.DB.Exec("UPDATE poubelles SET rappele = ''"); err != nil {
		t.Fatal(err)
	}
	if l := envois(a19h); len(l[0]) != 0 || len(l[2]) != 1 {
		t.Errorf("déjà sorti : %v", l)
	}
	lea.Post("/poubelles/1/sorti", map[string]string{"jour": cle(demain), "sorti": "0"})
	if _, p := marie.Get("/poubelles"); strings.Contains(p, "sorti par") {
		t.Error("remis à sortir")
	}
	// Modifier, chercher ailleurs, supprimer.
	x := bon()
	x["rythme"], x["ferie"] = "mois1", "semaine"
	if _, p := marie.Post("/poubelles/1", x); !strings.Contains(p, "1er "+jours[numero(demain)]+" du mois") {
		t.Error("modification")
	}
	if code, _ := marie.Get("/poubelles/1"); code != 200 {
		t.Errorf("formulaire : %d", code)
	}
	if code, _ := lea.Get("/poubelles/1"); code != http.StatusForbidden {
		t.Errorf("Léa ouvre le réglage : %d", code)
	}
	if _, p := marie.Post("/poubelles/1/supprimer", nil); strings.Contains(p, `href="/poubelles/1"`) {
		t.Error("suppression")
	}
}

// Bac confié à un enfant à qui le module est caché : il ne recevrait rien,
// les parents sont prévenus.
func TestRappelModuleCache(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	marie.Get("/poubelles/nouveau")
	f, _ := a.Q.FamilleParID(ctx, 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	ici := time.Now().In(lieu)
	jourBac := string(rune('0' + numero(ici.AddDate(0, 0, 1))))
	marie.Post("/poubelles", map[string]string{"nom": "Verre", "emoji": "🟢", "jour": jourBac, "rythme": semaine, "rappel": "19", "membre": "2"})
	if code, _ := marie.Post("/famille/membres/2/modules", nil); code != 200 {
		t.Fatalf("modules cachés : %d", code)
	}
	bacs, _ := a.Q.PoubellesARappeler(ctx)
	_, l, err := (&Module{a: a}).aRappeler(ctx, bacs, time.Date(ici.Year(), ici.Month(), ici.Day(), 19, 0, 0, 0, lieu))
	if err != nil || len(l[0]) != 1 || len(l[2]) != 0 {
		t.Errorf("parents %v, Léa %v, %v", l[0], l[2], err)
	}
}
