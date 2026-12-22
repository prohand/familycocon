// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

// Résumé du soir : au choix (coupé au départ, même pour un parent) ; entre
// 19 h et 21 h, une seule fois ; selon les droits ; rien si demain est vide.
func TestResumeSoir(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var recus []string
	a.Push.envoyer = func(_ context.Context, _ *webpush.Abonnement, corps []byte, _ webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		recus = append(recus, string(corps))
		return nil
	}
	prevu := true
	a.AjouterDemain("agenda", 2, func(_ context.Context, _ *Contexte, _, _ time.Time) ([]string, error) {
		if !prevu {
			return nil, nil
		}
		return []string{"🗓️ 14 h 00 · Dentiste"}, nil
	})
	a.AjouterDemain("ecole", 1, func(_ context.Context, _ *Contexte, _, _ time.Time) ([]string, error) {
		return nil, nil
	})
	a.AjouterDemain("budget", 3, func(_ context.Context, _ *Contexte, _, _ time.Time) ([]string, error) {
		if !prevu {
			return nil, nil
		}
		return []string{"💶 Loyer"}, nil
	})
	a.AjouterEcheances("anniversaires", func(_ context.Context, _ donnees.Famille, debut, _ time.Time) ([]Echeance, error) {
		if !prevu {
			return nil, nil
		}
		return []Echeance{{Jour: debut, Titre: "Anniversaire de Paul", Emoji: "🎂", Module: "anniversaires"},
			{Jour: debut, Titre: "Secret de Marie", Emoji: "🔒", Module: "anniversaires", Pour: 1}}, nil
	})
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	cMarie := contexteDe(t, a, "marie")
	lea, err := a.Q.MembreParID(ctx, donneesMembre(2))
	if err != nil {
		t.Fatal(err)
	}
	cLea := a.NouveauContexte(lea, cMarie.Famille, "", nil)
	mer := time.Date(2026, 12, 23, 0, 0, 0, 0, cMarie.Lieu)
	ech := a.Echeances(ctx, cMarie.Famille, mer, mer.AddDate(0, 0, 1))
	if s := a.TexteSoir(ctx, cMarie, mer, ech); s != "🌙 Demain, mercredi 23 décembre\n🗓️ 14 h 00 · Dentiste\n💶 Loyer\n🎂 Anniversaire de Paul\n🔒 Secret de Marie" {
		t.Fatalf("texte de Marie : %q", s)
	}
	if s := a.TexteSoir(ctx, cLea, mer, ech); s != "🌙 Demain, mercredi 23 décembre\n🗓️ 14 h 00 · Dentiste\n🎂 Anniversaire de Paul" {
		t.Fatalf("texte de Léa : %q", s)
	}
	trop := make([]Echeance, 12)
	for i := range trop {
		trop[i] = Echeance{Jour: mer, Titre: "x", Emoji: "🎂", Module: "anniversaires"}
	}
	if s := a.TexteSoir(ctx, cLea, mer, trop); !strings.HasSuffix(s, "\n… et 4 autres") || strings.Count(s, "\n") != lignesSoirMax+1 {
		t.Fatalf("trop de lignes : %q", s)
	}

	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatal("abonnement")
	}
	maintenant := time.Now().In(cMarie.Lieu)
	a19h30 := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 19, 30, 0, 0, cMarie.Lieu)
	// Pas demandé : rien, même pour un parent.
	if n := a.envoyerSoirA(ctx, a19h30, true); n != 0 {
		t.Fatalf("%d résumés sans l'avoir demandé", n)
	}
	if _, p := marie.get("/moi"); !strings.Contains(p, `name="push_soir" value="1">`) {
		t.Fatal("réglage absent, ou coché au départ")
	}
	marie.post("/moi/notifications", map[string]string{"push_soir": "1"})
	if _, p := marie.get("/moi"); !strings.Contains(p, `name="push_soir" value="1" checked`) {
		t.Fatal("réglage non gardé")
	}
	for _, x := range []time.Time{a19h30.Add(-time.Hour), a19h30.Add(2 * time.Hour)} {
		if n := a.envoyerSoirA(ctx, x, true); n != 0 {
			t.Fatalf("%d résumés à %v", n, x)
		}
	}
	if n := a.envoyerSoirA(ctx, a19h30, true); n != 1 {
		t.Fatalf("%d résumés à 19 h 30, 1 attendu", n)
	}
	if n := a.envoyerSoirA(ctx, a19h30.Add(time.Hour), true); n != 0 {
		t.Fatalf("%d résumés envoyés deux fois", n)
	}
	for i := 0; i < 200; i++ {
		mu.Lock()
		l := len(recus)
		mu.Unlock()
		if l > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(recus) != 1 || !strings.Contains(recus[0], "Dentiste") || !strings.Contains(recus[0], `"url":"/agenda?date=`+a19h30.AddDate(0, 0, 1).Format("2006-01-02")+`"`) {
		t.Fatalf("reçu : %v", recus)
	}
	mu.Unlock()
	// Rien de prévu demain : pas de notification.
	prevu = false
	if n := a.EnvoyerSoir(ctx, maintenant); n != 0 {
		t.Fatalf("%d résumés vides", n)
	}
}
