// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Tâche à tour de rôle entre deux parents, l'un quitte la famille : l'autre
// peut encore modifier la tâche sans rien changer d'autre.
func TestRevueVieTourResteSeul(t *testing.T) {
	b, _ := bancRiche(t)
	b.marie.Get("/famille")
	b.marie.Post(fmt.Sprintf("/famille/membres/%d/retirer", b.parID["Paul"]), nil)
	_, page := b.marie.Get("/taches/4/modifier")
	if strings.Contains(page, `value="tour" selected`) {
		t.Error("le formulaire propose encore « À tour de rôle », avec une seule personne")
	}
	if !strings.Contains(page, fmt.Sprintf(`value="%d" selected`, b.parID["Marie"])) {
		t.Error("Marie, seule du tour, n'est pas choisie")
	}
}

// Une fiche d'opération régulière ne mène pas au module Abonnements s'il est coupé.
func TestRevueVieLienAbonnementsCoupe(t *testing.T) {
	b, _ := bancRiche(t)
	b.sql(`UPDATE familles SET modules = 'budget'`)
	code, p := b.marie.Get("/recurrences/1")
	if code != 200 {
		t.Fatal(code)
	}
	if strings.Contains(p, `href="/abonnements"`) {
		c, _ := b.marie.Get("/abonnements")
		t.Errorf("lien vers /abonnements, qui répond %d", c)
	}
}

// Supprimer un voyage : les dépenses de ses réservations restent au budget ;
// la question posée avant doit le dire (celle d'un projet le dit).
func TestRevueVieVoyageSupprimeDitCeQuiReste(t *testing.T) {
	b, _ := bancRiche(t)
	_, p := b.marie.Get("/voyages/1/modifier")
	i := strings.Index(p, `/voyages/1/supprimer"`)
	if i < 0 {
		t.Fatal("bouton absent")
	}
	question := p[i:min(len(p), i+300)]
	b.marie.Post("/voyages/1/supprimer", nil)
	if b.un(`SELECT count(*) FROM voyages`) != "0" {
		t.Fatal("pas supprimé")
	}
	if b.un(`SELECT count(*) FROM operations WHERE id = 6`) == "1" && !strings.Contains(question, "budget") {
		t.Errorf("« Train » reste au budget sans le dire : %s", question)
	}
}

// Comme pour les notes : la nouvelle d'un projet ou d'un voyage supprimé.
func TestRevueVieNouvelleProjetVoyage(t *testing.T) {
	for _, x := range []struct{ url, table string }{{"/projets", "projets"}, {"/voyages", "voyages"}} {
		b, _ := bancRiche(t)
		jour := essai.Maintenant().AddDate(0, 0, 40).Format("2006-01-02")
		creer := func(nom string) string {
			b.marie.Get(x.url + "/nouveau")
			c, p := b.marie.Post(x.url, map[string]string{"nom": nom, "emoji": "🌱", "du": jour, "au": jour, "voyageur": fmt.Sprint(b.parID["Marie"])})
			if c != 200 {
				t.Fatalf("%s %d %.300s", x.url, c, p)
			}
			return b.un(`SELECT max(id) FROM ` + x.table)
		}
		a := creer("Premier")
		b.marie.Post(x.url+"/"+a+"/supprimer", nil)
		creer("Second")
		_, page := b.marie.Get("/activite")
		vu := false
		for _, m := range reNouvelle.FindAllStringSubmatch(page, -1) {
			if strings.Contains(m[2], "Premier") {
				vu = true
				if c, f := b.marie.Get(m[1]); m[1] != x.url && strings.Contains(f, "Second") { // la liste : bon
					t.Errorf("« Premier » (supprimé) ouvre « Second » : %s %d", m[1], c)
				}
			}
		}
		if !vu {
			t.Error(x.url, ": nouvelle absente")
		}
	}
}

var reNouvelle = regexp.MustCompile(`(?s)<a[^>]*href="(/[^"]*)"[^>]*>(.*?)</a>`)

// Tâche à tour de rôle (Marie, Léa, Paul) à la corbeille quand Paul part :
// remise, celui dont c'était le tour le garde (comme si elle n'y était pas).
func TestRevueVieTourCorbeilleDepart(t *testing.T) {
	reQui := regexp.MustCompile(`(?s)Vaisselle\s*<small>(\S+) 🔄`)
	for passes := range 6 { // toutes les places du tour, à 3 puis à 2 (quel que soit le jour)
		qui := map[bool]string{}
		avant := ""
		for _, corbeille := range []bool{false, true} {
			b, _ := bancRiche(t)
			b.sql(`DELETE FROM taches_tours_passes`)
			b.sql(`INSERT INTO taches_tours_passes (tache_id,numero,crans,passe_le) VALUES (1,0,?,0)`, passes+3)
			lire := func() string {
				_, p := b.marie.Get("/taches")
				if m := reQui.FindStringSubmatch(p); m != nil {
					return m[1]
				}
				return "?"
			}
			avant = lire()
			if corbeille {
				b.jeter(b.marie, "/taches/1")
			}
			b.marie.Get("/famille")
			b.marie.Post(fmt.Sprintf("/famille/membres/%d/retirer", b.parID["Paul"]), nil)
			if corbeille {
				b.action(b.marie, "remettre")
			}
			qui[corbeille] = lire()
		}
		if avant != "Paul" && qui[true] != avant {
			t.Errorf("c'était à %s, la tâche remise est à %s", avant, qui[true])
		}
	}
}
