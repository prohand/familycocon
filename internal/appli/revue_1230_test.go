// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/webpush"
)

// Un rappel qui dit « Dans 15 min » ou « Demain » n'est ni gardé des heures
// par le service de push, ni renvoyé quand il est devenu faux ou inutile.
func TestRevueRappelValidite(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	a.Push.attentes = []time.Duration{time.Millisecond, time.Millisecond}
	envois := make(chan time.Duration, 20)
	a.Push.envoyer = func(_ context.Context, _ *webpush.Abonnement, _ []byte, o webpush.Options) error {
		envois <- o.Duree
		return errors.New("service injoignable")
	}
	marie.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode >= 300 {
		t.Fatal(err, rep)
	}
	if _, err := a.DB.Exec("UPDATE membres SET push_modules = 'rappels'"); err != nil {
		t.Fatal(err)
	}
	lu := 0
	for _, x := range []struct {
		nom    string
		v      Validite
		essais int
		max    time.Duration
	}{
		{"sans limite", Validite{}, 3, 12 * time.Hour},
		{"dans une heure", Validite{Jusqua: time.Now().Add(time.Hour)}, 3, time.Hour},
		{"dépassé", Validite{Jusqua: time.Now()}, 1, time.Minute},
		{"fait après le premier essai", Validite{Texte: func(context.Context) string { return "" }}, 1, 12 * time.Hour},
		{"fait après le deuxième", Validite{Texte: func(context.Context) string { lu++; return map[int]string{1: "encore"}[lu] }}, 2, 12 * time.Hour},
	} {
		a.Rappeler(ctx, 1, moduleRappels, x.nom, "/", nil, x.v)
		n := 0
		for fini := false; !fini; {
			select {
			case d := <-envois:
				n++
				if d <= 0 || d > x.max {
					t.Errorf("%s : gardé %v", x.nom, d)
				}
			case <-time.After(300 * time.Millisecond):
				fini = true
			}
		}
		if n != x.essais {
			t.Errorf("%s : %d essais, attendu %d", x.nom, n, x.essais)
		}
	}
	// « Demain », dit à 18 h : jusqu'à minuit, même la nuit du changement d'heure.
	paris, _ := time.LoadLocation("Europe/Paris")
	if f := FinDeJour(time.Date(2027, 3, 28, 1, 0, 0, 0, paris)).Jusqua; !f.Equal(time.Date(2027, 3, 29, 0, 0, 0, 0, paris)) {
		t.Errorf("fin du jour : %v", f)
	}
}
