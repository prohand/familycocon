// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestVoyages(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); budget.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/voyages/nouveau")
	lea.Get("/voyages")
	champs := func(nom, du, au string, qui ...string) url.Values {
		return url.Values{"nom": {nom}, "du": {du}, "au": {au}, "voyageur": qui, "budget": {"500"}, "adresse": {"1 rue du Port"}, "emoji": {"🏖️"}}
	}
	for nom, x := range map[string]url.Values{
		"sans nom": champs("", cle(3), cle(5), "1"), "à l'envers": champs("A", cle(5), cle(3), "1"), "personne": champs("A", cle(3), cle(5)),
		"inconnu": champs("A", cle(3), cle(5), "99"), "trop long": champs("A", cle(3), cle(900), "1"),
	} {
		if code, _ := marie.PostValeurs("/voyages", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, _ := lea.PostValeurs("/voyages", champs("A", cle(3), cle(5), "2")); code != 403 {
		t.Errorf("Léa crée un voyage : %d", code)
	}
	absences := func() []donnees.Absence {
		t.Helper()
		l, err := a.Q.ExportAbsences(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	code, p := marie.PostValeurs("/voyages", champs("Bretagne", cle(3), cle(5), "1", "2"))
	if code != 200 || !strings.Contains(p, "Dans 3 jours") || !strings.Contains(p, "openstreetmap.org") {
		t.Fatalf("créer : %d", code)
	}
	if l := absences(); len(l) != 2 || l[0].Motif != "Bretagne" || l[0].Du != cle(3) || !l[0].VoyageID.Valid {
		t.Fatalf("absences : %+v", l)
	}
	// Réservation, écrite au budget ; les prix sont pour les parents.
	marie.Get("/voyages/1")
	if code, _ := marie.Post("/voyages/1/resas", map[string]string{"genre": "transport", "titre": "Train", "heure": "09:40"}); code != 400 {
		t.Errorf("heure sans jour : %d", code)
	}
	_, p = marie.Post("/voyages/1/resas", map[string]string{"genre": "transport", "titre": "Train aller", "jour": cle(3), "heure": "09:40", "reference": "ABC123", "prix": "123,45", "budget": "1"})
	if !strings.Contains(p, "123,45") || !strings.Contains(p, "Réf. ABC123") || !strings.Contains(p, "Noté au budget") || !strings.Contains(p, "376,55") {
		t.Error("réservation avec son prix")
	}
	if code, p := lea.Get("/voyages/1"); code != 200 || !strings.Contains(p, "Train aller") || strings.Contains(p, "123,45") || strings.Contains(p, "500,00") || strings.Contains(p, "376,55") || strings.Contains(p, "Total :") {
		t.Errorf("Léa voit le train, pas les prix : %d", code)
	}
	if code, _ := lea.Post("/voyages/1/resas", map[string]string{"genre": "transport", "titre": "X"}); code != 403 {
		t.Errorf("Léa ajoute une réservation : %d", code)
	}
	if _, p := marie.Get("/budget"); !strings.Contains(p, "Train aller") {
		t.Error("au budget")
	}
	m := &Module{a: a}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	if l, err := m.echeances(t.Context(), f, debut, debut.AddDate(0, 0, 7)); err != nil || len(l) != 2 || l[0].Titre != "Départ : Bretagne" || l[1].Titre != "09:40 Train aller · Bretagne" {
		t.Errorf("échéances : %v %v", l, err)
	}
	marie.Get("/voyages/1")
	marie.Post("/voyages/resas/1/supprimer", nil)
	if _, p := marie.Get("/budget"); strings.Contains(p, "Train aller") {
		t.Error("la dépense part avec la réservation")
	}

	// Valise : toute la famille ; rien en double.
	lea.Get("/voyages/1")
	lea.Post("/voyages/1/valise", map[string]string{"membre": "2", "texte": "Doudou\n\nLampe  de poche\ndoudou"})
	lea.Post("/voyages/1/valise", map[string]string{"modele": "papiers"})
	_, p = lea.Post("/voyages/1/valise", map[string]string{"modele": "papiers"})
	if strings.Count(p, `aria-label="Retirer `) != 2+len(modeles[1].Affaires) || !strings.Contains(p, "Lampe de poche") {
		t.Errorf("valise : %d affaires", strings.Count(p, `aria-label="Retirer `))
	}
	lea.Htmx = true
	if _, p := lea.Post("/voyages/affaires/1/cocher", map[string]string{"pret": "1"}); !strings.Contains(p, `id="valise"`) || !strings.Contains(p, "1 / 7") {
		t.Error("cocher")
	}
	lea.Htmx = false
	if code, _ := lea.Post("/voyages/1/valise", map[string]string{"membre": "99", "texte": "X"}); code != 400 {
		t.Errorf("pour quelqu'un qui ne part pas : %d", code)
	}

	// Nouvelles dates, une personne de moins : les absences suivent.
	marie.Get("/voyages/1/modifier")
	marie.PostValeurs("/voyages/1", champs("Bretagne", cle(10), cle(12), "2"))
	if l := absences(); len(l) != 1 || l[0].Du != cle(10) || l[0].MembreID != 2 {
		t.Fatalf("absences refaites : %+v", l)
	}
	// Un voyage fini ne crée pas d'absence.
	marie.PostValeurs("/voyages", champs("Été dernier", cle(-100), cle(-90), "1", "2"))
	if l := absences(); len(l) != 1 {
		t.Errorf("voyage passé : %+v", l)
	}
	if _, p := marie.Get("/chercher?q=ete"); !strings.Contains(p, "Été dernier") {
		t.Error("recherche")
	}
	marie.Get("/voyages/1/modifier")
	marie.Post("/voyages/1/supprimer", nil)
	if l := absences(); len(l) != 0 {
		t.Errorf("voyage supprimé : %+v", l)
	}
	// Toute la famille est partie : le voyage est nommé une seule fois.
	marie.Get("/voyages")
	marie.PostValeurs("/voyages", champs("Bretagne", cle(0), cle(1), "1", "2"))
	if _, p := marie.Get("/"); strings.Contains(p, "sans Marie") || !strings.Contains(p, "🧳 Bretagne") || !strings.Contains(p, "en ce moment") {
		t.Error("accueil : le voyage en cours")
	}
	// Départ de Léa.
	marie.Get("/famille")
	marie.Post("/famille/membres/2/retirer", map[string]string{"mdp": "un grand nid douillet"})
	if l, _ := a.Q.VoyageursFamille(t.Context(), 1); len(l) != 2 {
		t.Errorf("voyageurs après le départ : %v", l)
	}
}

// Réservation notée au budget et envoyée deux fois : une seule des deux côtés.
func TestReservationEnvoyeeDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); budget.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	j := essai.Maintenant().AddDate(0, 0, 5).Format(formatJour)
	marie.Get("/voyages/nouveau")
	marie.PostValeurs("/voyages", url.Values{"nom": {"Bretagne"}, "du": {j}, "au": {j}, "voyageur": {"1"}, "budget": {"500"}})
	x := map[string]string{"genre": "transport", "titre": "Train", "prix": "100", "budget": "1", "vue": "0"}
	for range 2 {
		if code, _ := marie.Post("/voyages/1/resas", x); code != 200 {
			t.Errorf("envoi : %d", code)
		}
	}
	var resas, ops int
	a.DB.QueryRow("SELECT count(*) FROM voyages_resas").Scan(&resas)
	a.DB.QueryRow("SELECT count(*) FROM operations").Scan(&ops)
	if resas != 1 || ops != 1 {
		t.Errorf("%d réservation(s) et %d opération(s), une de chaque attendue", resas, ops)
	}
	// Un second billet identique, noté juste après depuis la page revenue.
	_, p := marie.Get("/voyages/1")
	x["vue"] = essai.Trouver(t, p, `name="vue" value="(\d+)"`)
	marie.Post("/voyages/1/resas", x)
	a.DB.QueryRow("SELECT count(*) FROM voyages_resas").Scan(&resas)
	a.DB.QueryRow("SELECT count(*) FROM operations").Scan(&ops)
	if x["vue"] == "0" || resas != 2 || ops != 2 {
		t.Errorf("second billet : %d réservation(s) et %d opération(s), deux de chaque attendues", resas, ops)
	}
}
