// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestGardeAlternee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/absences")
	lea.Get("/agenda/absences")
	if code, _ := lea.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(0)}); code != 403 {
		t.Errorf("réglée par un enfant : %d", code)
	}
	for nom, x := range map[string]map[string]string{"parent": {"membre": "1", "debut": cle(0)}, "sans date": {"membre": "2"}, "trop loin": {"membre": "2", "debut": cle(900)}} {
		if code, _ := marie.Post("/agenda/garde", x); code != 400 {
			t.Errorf("%s : %d", nom, code)
		}
	}
	// Arrivée il y a 10 jours : partie depuis 3 jours, retour dans 4 jours.
	if _, p := marie.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(-10), "chez": "Papa"}); !strings.Contains(p, "🧳 chez Papa") {
		t.Fatal("réglage")
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "🧳 sans Léa") {
		t.Error("à côté de la date")
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	titres := func() string {
		l, err := (&Module{a: a}).echeances(t.Context(), f, debut, debut.AddDate(0, 0, 14))
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, e := range l {
			s = append(s, e.Jour.Format("2006-01-02")+" "+e.Titre)
		}
		return strings.Join(s, ", ")
	}
	if s := titres(); s != cle(4)+" Léa revient à la maison, "+cle(11)+" Léa part chez Papa" {
		t.Error(s)
	}
	// Semaine en cours échangée : Léa est là.
	if code, _ := marie.Post("/agenda/garde/2/echanger", map[string]string{"semaine": cle(-2), "echange": "1"}); code != 400 {
		t.Errorf("pas un début de semaine : %d", code)
	}
	marie.Post("/agenda/garde/2/echanger", map[string]string{"semaine": cle(-3), "echange": "1"})
	if _, p := marie.Get("/"); strings.Contains(p, "🧳 sans Léa") {
		t.Error("échangée")
	}
	if s := titres(); s != cle(11)+" Léa part chez Papa" {
		t.Error("échéances après l'échange :", s)
	}
	// Même date : l'échange reste. Autre date : on repart de zéro.
	marie.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(-10), "chez": "Tom"})
	if l, _ := a.Q.EchangesFamille(t.Context(), 1); len(l) != 1 {
		t.Error("échange perdu")
	}
	marie.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(-9)})
	if l, _ := a.Q.EchangesFamille(t.Context(), 1); len(l) != 0 {
		t.Error("échange d'un autre calendrier")
	}
	if _, p := marie.Post("/agenda/garde/2/supprimer", nil); strings.Contains(p, "🧳 chez") {
		t.Error("retirée")
	}
}

// Garde réglée il y a plus d'un an : son nom change encore, sans perdre les
// semaines échangées ; une autre date aussi ancienne est refusée.
func TestGardeAncienneRenommee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	cle := func(j int) string { return essai.Maintenant().AddDate(0, 0, j).Format("2006-01-02") }
	if err := a.Q.NoterGarde(t.Context(), donnees.NoterGardeParams{MembreID: 2, FamilleID: 1, Debut: cle(-400), Depuis: cle(-400), Chez: "Papa"}); err != nil {
		t.Fatal(err)
	}
	marie.Get("/agenda/absences")
	if code, _ := marie.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(-400), "chez": "Papa à Lyon"}); code != 200 {
		t.Fatalf("même date, autre nom : %d", code)
	}
	if l, _ := a.Q.GardesFamille(t.Context(), 1); len(l) != 1 || l[0].Chez != "Papa à Lyon" || l[0].Depuis != cle(-400) {
		t.Errorf("garde : %+v", l)
	}
	if code, _ := marie.Post("/agenda/garde", map[string]string{"membre": "2", "debut": cle(-399)}); code != 400 {
		t.Errorf("autre date trop ancienne : %d", code)
	}
}

// Fois déplacée : « Qui emmène cette fois ? » parle de sa nouvelle date ;
// annulée, il est refusé.
func TestConducteurFoisDeplacee(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "repetition": "semaine"})
	marie.Post("/agenda/1/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(9), "heure_debut": "18:00", "heure_fin": "19:00"})
	_, p := marie.Post("/agenda/1/conducteur", map[string]string{"jour": cle(7), "conducteur": "1"})
	if voulu := strings.ToLower(appli.DateLongue(d0.AddDate(0, 0, 9))); !strings.Contains(p, voulu+" : Marie emmène") {
		t.Errorf("attendu %q", voulu)
	}
	marie.Post("/agenda/1/sauter", map[string]string{"jour": cle(14)})
	if code, _ := marie.Post("/agenda/1/conducteur", map[string]string{"jour": cle(14), "conducteur": "1"}); code != 400 {
		t.Errorf("fois annulée : %d", code)
	}
}
