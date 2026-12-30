// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"familycocon/internal/config"
)

// Serveur éteint chaque nuit à l'heure de la sauvegarde : elle se fait au
// démarrage, et la carte Serveur ne montre pas ✅ pour une copie de dix jours.
func TestRevueSauvegardeRattrapee(t *testing.T) {
	a, _, marie := familleTest(t)
	ctx := t.Context()
	a.Config.SauvegardeA = "03:30"
	matin := time.Date(2027, 3, 10, 8, 0, 0, 0, time.Local)
	for _, x := range []struct {
		nom      string
		derniere time.Time
		attente  time.Duration
	}{
		{"jamais", time.Time{}, 2 * time.Minute},
		{"dix jours", matin.AddDate(0, 0, -10), 2 * time.Minute},
		{"rattrapée hier à 8 h 02", matin.Add(-24*time.Hour + 2*time.Minute), 2 * time.Minute},
		{"cette nuit", time.Date(2027, 3, 10, 3, 30, 4, 0, time.Local), 19*time.Hour + 30*time.Minute},
	} {
		if !x.derniere.IsZero() {
			a.noterSauvegarde(ctx, EtatSauvegarde{Le: x.derniere.Unix(), OK: true})
		}
		if d := a.premiereSauvegarde(ctx, matin).Sub(matin); d != x.attente {
			t.Errorf("%s : dans %v, attendu %v", x.nom, d, x.attente)
		}
	}
	for jours, veut := range map[int]string{0: "✅", 1: "✅", 10: "depuis 10 jours"} {
		a.noterSauvegarde(ctx, EtatSauvegarde{Le: time.Now().AddDate(0, 0, -jours).Add(-time.Hour).Unix(), OK: true})
		_, page := marie.get("/famille")
		_, page, _ = strings.Cut(page, "Dernière sauvegarde")
		page, _, _ = strings.Cut(page, "Essai de restauration")
		if !strings.Contains(page, veut) {
			t.Errorf("il y a %d jours : %s", jours, page)
		}
	}
}

// Stockage distant qui refuse tout : les parents sont prévenus à la troisième
// nuit, et l'essai de la semaine n'est pas noté réussi.
func TestRevueCopieDistanteRatee(t *testing.T) {
	a, _, _ := familleTest(t)
	ctx := context.Background()
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer s3.Close()
	a.Config.S3 = &config.S3{Adresse: s3.URL, Region: "fr-par", Seau: "cocon", CleAcces: "AK", Secret: "essai"}
	a.Config.CleSauvegarde = make([]byte, 32)
	for nuit := 1; nuit <= 3; nuit++ {
		a.sauvegarder(ctx, filepath.Join(a.Config.Donnees, "sauvegardes"))
		if b, _ := a.Q.LireServeur(ctx, cleAlerte); strings.Contains(string(b), "3 fois de suite") != (nuit == 3) {
			t.Errorf("nuit %d : alerte %q", nuit, b)
		}
	}
	if e, ok := a.dernierEssai(ctx); ok && e.OK {
		t.Error("essai noté réussi sans copie distante")
	}
}
