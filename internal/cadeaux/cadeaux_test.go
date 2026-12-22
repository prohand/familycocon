// SPDX-License-Identifier: GPL-3.0-or-later

package cadeaux

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Le secret : la personne concernée ne doit rien apprendre, nulle part.
func TestCadeaux(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)            // n° 1
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/cadeaux/nouveau")
	lea.Get("/cadeaux/nouveau")
	paul.Get("/cadeaux/nouveau")

	for nom, x := range map[string]map[string]string{
		"sans titre": {"pour": "2"}, "inconnu": {"pour": "99", "titre": "A"}, "lien piégé": {"pour": "2", "titre": "A", "lien": "javascript:alert(1)"},
		"lien sans site": {"pour": "2", "titre": "A", "lien": "https://"}, "prix": {"pour": "2", "titre": "A", "prix": "cher"},
	} {
		if code, _ := marie.Post("/cadeaux", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}

	// Marie : une envie (n° 1). Paul et Léa : une surprise pour elle (n° 2).
	marie.Post("/cadeaux", map[string]string{"pour": "1", "titre": "Théière bleue", "lien": "https://exemple.fr/theiere", "prix": "25"})
	if _, p := lea.Post("/cadeaux", map[string]string{"pour": "1", "titre": "Montgolfière", "detail": "vol surprise"}); !strings.Contains(p, "Montgolfière") {
		t.Fatal("Léa voit son idée")
	}
	if _, p := paul.Post("/cadeaux/1/reserver", nil); !strings.Contains(p, "Vous vous en occupez") || !strings.Contains(p, "Montgolfière") || !strings.Contains(p, "Idée de Léa") {
		t.Fatal("Paul réserve et voit la surprise")
	}
	if _, p := lea.Get("/cadeaux?pour=1"); !strings.Contains(p, "Paul s&#39;en occupe") && !strings.Contains(p, "Paul s'en occupe") {
		t.Error("Léa voit que Paul s'en occupe")
	}

	secret := func(quand string) {
		t.Helper()
		for _, u := range []string{"/", "/cadeaux", "/cadeaux?pour=1", "/cadeaux?pour=2", "/cadeaux/1", "/chercher?q=montgol", "/chercher?q=vol+surprise", "/activite", "/famille/export.json"} {
			code, p := marie.Get(u)
			if code != 200 && u != "/cadeaux/1" {
				t.Errorf("%s : %d", u, code)
			}
			for _, mot := range []string{"Montgolfière", "vol surprise", "en occupe", "Paul s", "reserve_par\":3"} {
				if strings.Contains(strings.ReplaceAll(p, "q=vol", ""), mot) && !(mot == "vol surprise" && strings.HasPrefix(u, "/chercher")) {
					t.Errorf("%s : %s montre « %s » à Marie", quand, u, mot)
				}
			}
		}
	}
	secret("réservé")
	for _, u := range []string{"/cadeaux/2/reserver", "/cadeaux/2/supprimer", "/cadeaux/2", "/cadeaux/2/offert"} {
		if code, p := marie.Post(u, map[string]string{"titre": "X"}); code != 404 || strings.Contains(p, "Montgolfière") {
			t.Errorf("%s : %d (doit être introuvable)", u, code)
		}
	}
	// Réserver dans sa propre liste : même réponse, réservé ou non.
	if code, _ := marie.Post("/cadeaux/1/reserver", nil); code != 403 {
		t.Errorf("sa propre liste : %d", code)
	}
	if code, _ := lea.Post("/cadeaux/1/reserver", nil); code != 409 {
		t.Errorf("déjà pris : %d", code)
	}
	if code, _ := lea.Post("/cadeaux/1/offert", nil); code != 409 {
		t.Errorf("offert par une autre personne : %d", code)
	}
	if code, _ := lea.Post("/cadeaux/1", map[string]string{"titre": "Autre chose"}); code != 403 {
		t.Errorf("Léa change l'envie de Marie : %d", code)
	}

	// Les nouvelles : jamais une liste vide (toute la famille), jamais elle.
	m := &Module{a: a}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	for _, x := range []struct{ auteur, pour int64 }{{1, 1}, {2, 1}, {3, 2}, {1, 2}} {
		mb, err := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: x.auteur, FamilleID: 1})
		if err != nil {
			t.Fatal(err)
		}
		l := m.saufLui(t.Context(), a.NouveauContexte(mb, f, "", nil), x.pour)
		if len(l) == 0 || strings.Contains(strings.Trim(strings.ReplaceAll(sprint(l), " ", ","), "[]"), sprint(x.pour)) {
			t.Errorf("%d → %d : %v", x.auteur, x.pour, l)
		}
	}

	// Offert : à partir de là, elle le voit.
	lea.Post("/cadeaux/2/reserver", nil)
	secret("surprise réservée")
	lea.Post("/cadeaux/2/offert", nil)
	if _, p := marie.Get("/cadeaux"); !strings.Contains(p, "Montgolfière") || !strings.Contains(p, "offert le") {
		t.Error("offert : visible")
	}

	// « C'est son envie » : écrite par un parent, la personne la voit.
	marie.Post("/cadeaux", map[string]string{"pour": "2", "titre": "Trottinette", "envie": "1"})
	marie.Post("/cadeaux", map[string]string{"pour": "2", "titre": "Vélo rouge"})
	if _, p := lea.Get("/cadeaux"); !strings.Contains(p, "Trottinette") || strings.Contains(p, "Vélo rouge") {
		t.Error("liste de Léa")
	}

	// Départ de Paul : ce qu'il avait réservé redevient libre.
	marie.Get("/famille")
	marie.Post("/famille/membres/3/retirer", map[string]string{"mdp": "un grand nid douillet"})
	if x, err := a.Q.CadeauVisible(t.Context(), donnees.CadeauVisibleParams{ID: 1, FamilleID: 1, Membre: 2}); err != nil || x.ReservePar.Valid {
		t.Errorf("après le départ : %+v %v", x, err)
	}
	marie.Get("/famille")
	marie.Post("/famille/membres/2/retirer", map[string]string{"mdp": "un grand nid douillet"})
	if n, _ := a.Q.CompterCadeaux(t.Context(), donnees.CompterCadeauxParams{FamilleID: 1, PourID: 2}); n != 0 {
		t.Errorf("la liste de Léa part avec elle : %d", n)
	}
}

func sprint(x any) string { return fmt.Sprint(x) }
