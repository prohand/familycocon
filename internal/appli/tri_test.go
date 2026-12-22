// SPDX-License-Identifier: GPL-3.0-or-later

package appli_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Faire le tri : on propose les modules vides et jamais ouverts, on les
// masque, et rien n'est effacé.
func TestTri(t *testing.T) {
	vide := true
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		for _, m := range []string{"courses", "colis", "prets", "sondages"} {
			a.AjouterResume(m, func(context.Context, *appli.Contexte) appli.Resume { return appli.Resume{Vide: vide || m != "courses"} })
		}
		a.Route("GET /colis", "colis", appli.Membre, func(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
			a.Afficher(w, r, c, "moi", "Colis", "colis", nil)
		})
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	a.Menage(ctx)
	if _, p := marie.Get("/"); strings.Contains(p, "Faire le tri") {
		t.Error("proposé le premier jour")
	}
	// Deux mois sans ouvrir quoi que ce soit.
	vieux := auj.AddDate(0, 0, -60).Format("2006-01-02")
	for _, m := range []string{"courses", "colis", "prets", "sondages"} {
		if err := a.Q.OublierUsage(ctx, donnees.OublierUsageParams{FamilleID: 1, Module: m}); err != nil {
			t.Fatal(err)
		}
		if err := a.Q.CommencerUsage(ctx, donnees.CommencerUsageParams{FamilleID: 1, Module: m, Jour: vieux}); err != nil {
			t.Fatal(err)
		}
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "4 modules que personne") {
		t.Error("pas proposé")
	}
	if _, p := lea.Get("/"); strings.Contains(p, "personne n&#39;utilise") || strings.Contains(p, "/famille/tri") {
		t.Error("proposé à un enfant")
	}
	// Un module rempli attend trois mois, et n'est jamais coché d'avance.
	vide = false
	_, p := marie.Get("/famille/tri")
	if strings.Contains(p, "masquer_courses") || !strings.Contains(p, `name="masquer_colis" value="1" checked`) {
		t.Error("page du tri")
	}
	// Ouvrir un module le note.
	marie.Get("/colis")
	l, _ := a.Q.UsageModules(ctx, 1)
	for _, u := range l {
		if u.Module == "colis" && u.Jour != auj.Format("2006-01-02") {
			t.Errorf("ouverture non notée : %s", u.Jour)
		}
	}
	if code, _ := marie.Post("/famille/tri", nil); code != 400 {
		t.Errorf("rien de coché : %d", code)
	}
	marie.Post("/famille/tri", map[string]string{"masquer_prets": "1", "masquer_sondages": "1"})
	f, _ := a.Q.FamilleParID(ctx, 1)
	if m := "," + f.Modules + ","; strings.Contains(m, ",prets,") || !strings.Contains(m, ",colis,") || f.TriLe != auj.Format("2006-01-02") {
		t.Errorf("après le tri : %s %s", f.Modules, f.TriLe)
	}
	if l, _ := a.Q.UsageModules(ctx, 1); strings.Contains(strings.Join(modulesDe(l), ","), "prets") {
		t.Error("module masqué encore suivi")
	}
	// Plus proposé avant trois mois.
	if _, p := marie.Get("/"); strings.Contains(p, "/famille/tri") {
		t.Error("encore proposé")
	}
}

func modulesDe(l []donnees.ModuleUsage) (out []string) {
	for _, u := range l {
		out = append(out, u.Module)
	}
	return out
}
