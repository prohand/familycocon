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

// Résumé de la semaine : le texte suit les droits du membre (réservé aux
// parents, privé, modules cachés à un enfant) ; envoyé le dimanche entre
// 18 h et 21 h, une seule fois ; coupé dans Moi › Notifications ; muet
// pendant les heures calmes.
func TestResumeSemaine(t *testing.T) {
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
	a.AjouterSemaine("courses", 2, func(_ context.Context, _ *Contexte, _, _ time.Time) (string, error) { return "2 trucs", nil })
	a.AjouterSemaine("agenda", 1, func(_ context.Context, _ *Contexte, _, _ time.Time) (string, error) { return "3 événements", nil })
	a.AjouterSemaine("budget", 3, func(_ context.Context, _ *Contexte, _, _ time.Time) (string, error) { return "budget serré", nil })
	a.AjouterSemaine("notes", 4, func(_ context.Context, _ *Contexte, _, _ time.Time) (string, error) { return "", nil })
	// Mercredi : un anniversaire (pour tous), un secret de Marie (privé) ;
	// jeudi : une échéance des courses (cachées à Léa) et une du budget
	// (réservé aux parents).
	a.AjouterEcheances("anniversaires", func(_ context.Context, _ donnees.Famille, debut, _ time.Time) ([]Echeance, error) {
		mer := debut.AddDate(0, 0, 2)
		return []Echeance{{Jour: mer, Titre: "Anniversaire de Paul", Emoji: "🎂", Module: "anniversaires"},
			{Jour: mer, Titre: "Secret de Marie", Emoji: "🔒", Module: "anniversaires", Pour: 1}}, nil
	})
	a.AjouterEcheances("courses", func(_ context.Context, _ donnees.Famille, debut, _ time.Time) ([]Echeance, error) {
		return []Echeance{{Jour: debut.AddDate(0, 0, 3), Titre: "Promo", Emoji: "🛒", Module: "courses"}}, nil
	})
	a.AjouterEcheances("budget", func(_ context.Context, _ donnees.Famille, debut, _ time.Time) ([]Echeance, error) {
		return []Echeance{{Jour: debut.AddDate(0, 0, 3), Titre: "Impôts", Emoji: "💶", Module: "budget"}}, nil
	})
	// Léa (enfant) : tout sauf les courses.
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	visibles := map[string]string{}
	for _, m := range Catalogue {
		if m.Cle != "courses" {
			visibles["module_"+m.Cle] = "1"
		}
	}
	marie.get("/famille")
	marie.post("/famille/membres/2/modules", visibles)

	paris, _ := time.LoadLocation("Europe/Paris")
	maintenant := time.Now().In(paris)
	// Le prochain dimanche (au moins dans 1 jour), et sa semaine.
	dim := minuitDe(maintenant).AddDate(0, 0, 1)
	for dim.Weekday() != time.Sunday {
		dim = dim.AddDate(0, 0, 1)
	}
	lundi, finSem := dim.AddDate(0, 0, 1), dim.AddDate(0, 0, 8)
	ech := a.Echeances(ctx, familleEssai(t, a), lundi, finSem)
	cMarie := contexteDe(t, a, "marie")
	lea, err := a.Q.MembreParID(ctx, donneesMembre(2))
	if err != nil {
		t.Fatal(err)
	}
	cLea := a.NouveauContexte(lea, cMarie.Famille, "", nil)
	if s := a.TexteSemaine(ctx, cMarie, lundi, finSem, ech); s != "📅 Ta semaine : 3 événements, 2 trucs, budget serré\n"+
		"🎂 Mercredi : Anniversaire de Paul\n🔒 Mercredi : Secret de Marie\n💶 Jeudi : Impôts\n🛒 Jeudi : Promo" {
		t.Fatalf("texte de Marie : %q", s)
	}
	if s := a.TexteSemaine(ctx, cLea, lundi, finSem, ech); s != "📅 Ta semaine : 3 événements\n🎂 Mercredi : Anniversaire de Paul" {
		t.Fatalf("texte de Léa : %q", s)
	}

	// Marie (parent) l'a par défaut ; Léa (enfant) non.
	_, page := marie.get("/moi")
	if !strings.Contains(page, `name="push_semaine" value="1" checked`) {
		t.Fatal("résumé de la semaine non coché pour un parent")
	}
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatal("abonnement")
	}
	a18h30 := time.Date(dim.Year(), dim.Month(), dim.Day(), 18, 30, 0, 0, paris)
	for _, x := range []time.Time{a18h30.Add(-90 * time.Minute), a18h30.AddDate(0, 0, -1), a18h30.Add(3 * time.Hour)} {
		if n := a.envoyerSemaineA(ctx, x, true); n != 0 {
			t.Fatalf("%d résumés le %v, aucun attendu", n, x)
		}
	}
	if n := a.envoyerSemaineA(ctx, a18h30, true); n != 1 {
		t.Fatalf("%d résumés le dimanche à 18 h 30, 1 attendu", n)
	}
	if n := a.envoyerSemaineA(ctx, a18h30.Add(time.Hour), true); n != 0 {
		t.Fatalf("%d résumés envoyés deux fois", n)
	}
	attendre := func(n int) []string {
		for i := 0; i < 200; i++ {
			mu.Lock()
			l := len(recus)
			mu.Unlock()
			if l >= n {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), recus...)
	}
	if l := attendre(1); len(l) != 1 || !strings.Contains(l[0], "Ta semaine") || !strings.Contains(l[0], `"url":"/agenda?date=`+lundi.Format("2006-01-02")+`"`) {
		t.Fatalf("reçu : %v", l)
	}

	// Heures calmes autour de maintenant : rien.
	de, jusqua := maintenant.Add(-time.Hour).Format("15:04"), maintenant.Add(time.Hour).Format("15:04")
	marie.post("/moi/calme", map[string]string{"actives": "1", "de": de, "a": jusqua})
	if n := a.EnvoyerSemaine(ctx, maintenant); n != 1 {
		t.Fatalf("%d résumés, 1 attendu (en file)", n)
	}
	if l := attendre(2); len(l) != 1 {
		t.Fatalf("résumé reçu pendant les heures calmes : %v", l)
	}
	// Coupé dans Moi › Notifications : plus rien.
	marie.post("/moi/notifications", map[string]string{"push_rappels": "1"})
	if n := a.EnvoyerSemaine(ctx, maintenant); n != 0 {
		t.Fatalf("%d résumés après l'avoir coupé", n)
	}
}

// familleEssai : la famille d'essai (id 1).
func familleEssai(t *testing.T, a *App) donnees.Famille {
	t.Helper()
	f, err := a.Q.FamilleParID(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
