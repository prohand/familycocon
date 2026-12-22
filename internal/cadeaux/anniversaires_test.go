// SPDX-License-Identifier: GPL-3.0-or-later

package cadeaux

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/essai"
)

func TestAnniversaires(t *testing.T) {
	for jours, e := range map[int]int{22: 0, 21: 21, 19: 21, 18: 0, 8: 0, 7: 7, 5: 7, 4: 0, 0: 0} {
		if etapeAnniv(jours) != e {
			t.Errorf("%d jours : %d", jours, etapeAnniv(jours))
		}
	}
	if s := texteAnniv("Léa", 21, 2, 1); s != "🎁 Anniversaire de Léa dans 3 semaines : 2 idées notées, 1 déjà réservée" {
		t.Error(s)
	}

	a, srv := essai.NouvelleApp(t, func(a *appli.App) { contacts.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if _, err := a.DB.Exec("UPDATE membres SET naissance = '2016-06-22' WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	note := func() string { b, _ := a.Q.LireServeur(t.Context(), "anniv:2"); return string(b) }
	m.rappelerAnniversaires(t.Context(), time.Date(2027, 6, 1, 5, 0, 0, 0, time.UTC))
	if note() != "" {
		t.Error("trop tôt le matin")
	}
	m.rappelerAnniversaires(t.Context(), time.Date(2027, 6, 1, 10, 0, 0, 0, time.UTC))
	if note() != "2027-06-22/21" {
		t.Errorf("3 semaines avant : %q", note())
	}
	m.rappelerAnniversaires(t.Context(), time.Date(2027, 6, 15, 10, 0, 0, 0, time.UTC))
	if note() != "2027-06-22/7" {
		t.Errorf("une semaine avant : %q", note())
	}

	// La page Anniversaires : le nombre d'idées, sauf à la personne fêtée.
	marie.Get("/cadeaux/nouveau")
	marie.Post("/cadeaux", map[string]string{"pour": "2", "titre": "Trottinette"})
	if _, p := marie.Get("/anniversaires"); !strings.Contains(p, "1 idée") || !strings.Contains(p, "/cadeaux?pour=2") {
		t.Error("Marie voit l'idée")
	}
	if _, p := lea.Get("/anniversaires"); strings.Contains(p, "idée") {
		t.Error("Léa ne doit rien voir")
	}
}

// Une envie écrite par un parent pour l'enfant : l'enfant peut la retirer.
func TestRetirerSonEnvie(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	marie.Get("/cadeaux/nouveau?pour=2")
	if _, err := a.DB.Exec("INSERT INTO cadeaux (famille_id, pour_id, propose_par, titre, cree_le) VALUES (1, 2, 2, 'Vélo', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("UPDATE cadeaux SET propose_par = NULL"); err != nil {
		t.Fatal(err)
	}
	_, p := lea.Get("/cadeaux")
	if !strings.Contains(p, "Vélo") {
		t.Fatal("pas montrée à Léa")
	}
	if !strings.Contains(p, `action="/cadeaux/1/supprimer"`) {
		t.Fatal("bouton absent")
	}
	if code, p := lea.Post("/cadeaux/1/supprimer", nil); code != 200 || strings.Contains(p, "Vélo") {
		t.Errorf("%d", code)
	}
}
