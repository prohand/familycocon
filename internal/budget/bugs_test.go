// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"context"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// compterOps : toutes les opérations de la famille 1.
func compterOps(t *testing.T, q *donnees.Queries) int {
	t.Helper()
	ops, err := q.OperationsPeriode(context.Background(), donnees.OperationsPeriodeParams{FamilleID: 1, Du: "2000-01-01", Au: "2999-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	return len(ops)
}

// Revue du 17/12 : la prochaine date doit suivre la dernière déjà écrite,
// même après un changement de date (« faites » revenu à zéro).
func TestRevueDerniereGardee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	cle := func(jours int) string { return repetition.CleJour(auj.AddDate(0, 0, jours)) }

	// Loyer écrit il y a 5 jours.
	marie.Get("/budget/nouvelle")
	marie.Post("/budget", map[string]string{"montant": "800", "categorie": "logement", "libelle": "Loyer", "jour": cle(-5), "frequence": "mois"})
	if n := compterOps(t, a.Q); n != 1 {
		t.Fatalf("%d loyers, attendu 1", n)
	}
	_, page := marie.Get("/budget/recurrences")
	id := essai.Trouver(t, page, `href="/recurrences/(\d+)"`)
	champs := func(prochaine string) map[string]string {
		return map[string]string{"montant": "800", "categorie": "logement", "libelle": "Loyer", "frequence": "mois", "prochaine": prochaine}
	}
	// Prochaine fois repoussée (le compteur repart de zéro)…
	if code, p := marie.Post("/recurrences/"+id, champs(cle(20))); code != 200 {
		t.Fatalf("report refusé : %d\n%s", code, p)
	}
	// … puis ramenée avant la dernière déjà écrite : refusé.
	if code, _ := marie.Post("/recurrences/"+id, champs(cle(-10))); code != 400 {
		t.Fatalf("date avant la dernière écrite acceptée : %d", code)
	}
	marie.Get("/budget")
	if n := compterOps(t, a.Q); n != 1 {
		t.Fatalf("loyer écrit deux fois : %d", n)
	}
}

// Revue du 17/12 : « le 31 » ne devient pas « le 28 » après un changement
// de fréquence (la date affichée était ramenée au dernier jour du mois).
func TestRevueJourVouluGarde(t *testing.T) {
	auj := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	x := donnees.Recurrence{Debut: "2027-01-31", Frequence: "mois", Faites: 1} // prochaine : 28 février
	p, _ := Prochaine(x)
	if repetition.CleJour(p) != "2027-02-28" {
		t.Fatalf("prochaine : %v", p)
	}
	debut, faites, msg := Replanifier(x, "2027-02-28", "trimestre", auj)
	if msg != "" || faites != 0 {
		t.Fatalf("Replanifier : %q %d", msg, faites)
	}
	x.Debut, x.Frequence, x.Faites = debut, "trimestre", 0
	for k, attendu := range []string{"2027-02-28", "2027-05-31", "2027-08-31", "2027-11-30"} {
		if j, err := Occurrence(x.Debut, x.Frequence, int64(k)); err != nil || repetition.CleJour(j) != attendu {
			t.Errorf("fois %d : %v (%v), attendu %s", k, j, err, attendu)
		}
	}
	// Un vrai changement de jour (le 27) reste le 27.
	if debut, _, _ := Replanifier(x, "2027-02-27", "mois", auj); debut != "2027-02-27" {
		t.Errorf("le 27 : %q", debut)
	}
}

// Revue du 17/12 : un virement ponctuel vers le commun compte dans le
// quotidien : il a sa ligne et sa pastille (total = somme des lignes).
func TestRevueVirementDansLeQuotidien(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/nouvelle")
	marie.Post("/budget/virement", map[string]string{"montant": "500", "jour": jour})
	_, page := marie.Get("/budget?compte=perso&mois=" + jour[:7])
	if !strings.Contains(page, "cat=virement#operations") {
		t.Fatalf("virement sans ligne dans le quotidien :\n%s", page)
	}
	// Sa pastille, dans la liste filtrée (repliée tant qu'il y a peu d'opérations).
	if _, page = marie.Get("/budget?compte=perso&cat=virement&mois=" + jour[:7]); !strings.Contains(page, `<a class="pilule active" href="/budget?compte=perso&amp;mois=`+jour[:7]+`&amp;cat=virement#operations"`) {
		t.Fatalf("virement sans pastille :\n%s", page)
	}
}

// Revue du 17/12 : les catégories de virement ne se choisissent pas dans
// les formulaires ordinaires (faux virement sans moitié liée).
func TestRevueCategorieVirementRefusee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/nouvelle")
	for _, cat := range []string{"virement", "virement-recu"} {
		if code, _ := marie.Post("/budget", map[string]string{"montant": "5", "categorie": cat, "jour": jour}); code != 400 {
			t.Fatalf("catégorie %s acceptée : %d", cat, code)
		}
	}
	if n := compterOps(t, a.Q); n != 0 {
		t.Fatalf("%d opérations écrites", n)
	}
	// Une opération ordinaire ne devient pas un virement.
	marie.Post("/budget", map[string]string{"montant": "5", "categorie": "courses", "libelle": "Pain", "jour": jour})
	_, page := marie.Get("/budget")
	id := essai.Trouver(t, page, `href="/budget/(\d+)"`)
	if code, _ := marie.Post("/budget/"+id, map[string]string{"montant": "5", "categorie": "virement", "jour": jour}); code != 400 {
		t.Fatalf("opération changée en virement : %d", code)
	}
	// Ni une opération qui revient.
	marie.Post("/budget", map[string]string{"montant": "30", "categorie": "energie", "libelle": "Gaz", "jour": jour, "frequence": "mois"})
	_, page = marie.Get("/budget/recurrences")
	rid := essai.Trouver(t, page, `href="/recurrences/(\d+)"`)
	if code, _ := marie.Post("/recurrences/"+rid, map[string]string{"montant": "30", "categorie": "virement-recu", "libelle": "Gaz",
		"frequence": "mois", "prochaine": repetition.CleJour(essai.Maintenant().AddDate(0, 1, 3))}); code != 400 {
		t.Fatalf("récurrence changée en virement : %d", code)
	}
	// Un virement modifié garde sa catégorie.
	marie.Post("/budget/virement", map[string]string{"montant": "100", "jour": jour})
	_, page = marie.Get("/budget?compte=perso")
	vid := essai.Trouver(t, page, `href="/budget/(\d+)"`)
	if code, p := marie.Post("/budget/"+vid, map[string]string{"montant": "120", "jour": jour}); code != 200 {
		t.Fatalf("virement non modifié : %d\n%s", code, p)
	}
}

// Revue du 17/12 : prévu illisible : pas de « Disponible » faux sur l'accueil.
func TestRevueResumePrevuIllisible(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Get("/budget/nouvelle")
	marie.Post("/budget", map[string]string{"montant": "84,30", "categorie": "courses", "jour": jour})
	if _, page := marie.Get("/"); !strings.Contains(page, "Disponible") {
		t.Fatal("disponible absent de l'accueil")
	}
	// Les opérations qui reviennent deviennent illisibles.
	if _, err := a.DB.Exec(`ALTER TABLE recurrences RENAME TO recurrences_cachees`); err != nil {
		t.Fatal(err)
	}
	if _, page := marie.Get("/"); strings.Contains(page, "Disponible") {
		t.Fatal("disponible affiché sans le prévu du mois")
	}
}
