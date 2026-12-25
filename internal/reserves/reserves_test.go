// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

// « 7 Up » fini : c'est le nom d'un produit, pas 7 fois « Up ».
func TestFiniNomAvecNombre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "7 Up", "lieu": "cave", "nombre": "1"})
	marie.Post("/reserves/1/fini", nil)
	var nom, qte string
	if err := a.DB.QueryRow(`SELECT nom, quantite FROM produits`).Scan(&nom, &qte); err != nil || nom != "7 Up" || qte != "" {
		t.Fatalf("aux courses : %q %q %v", nom, qte, err)
	}
}

func TestReserves(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/reserves/nouveau")
	for nom, x := range map[string]map[string]string{
		"sans nom": {"lieu": "congelateur", "nombre": "1"}, "zéro": {"nom": "Pain", "lieu": "congelateur", "nombre": "0"},
		"lieu inconnu": {"nom": "Pain", "lieu": "cave secrète", "nombre": "1"}, "date": {"nom": "Pain", "lieu": "congelateur", "nombre": "1", "limite": "demain"},
	} {
		if code, _ := marie.Post("/reserves", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	marie.Post("/reserves", map[string]string{"nom": "Lasagnes", "lieu": "congelateur", "nombre": "2", "limite": cle(2)})
	code, p := marie.Post("/reserves", map[string]string{"nom": "Farine", "lieu": lieux[1].Cle, "nombre": "1"})
	if code != 200 || !strings.Contains(p, "Lasagnes") || !strings.Contains(p, "Farine") {
		t.Fatalf("liste : %d", code)
	}
	if _, p := marie.Get("/reserves?lieu=congelateur"); !strings.Contains(p, "Lasagnes") || strings.Contains(p, "Farine") {
		t.Error("filtre par endroit")
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "1 produit à finir") {
		t.Error("tuile")
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	if l, err := (&Module{a: a}).echeances(t.Context(), f, debut, debut.AddDate(0, 0, 7)); err != nil || len(l) != 1 || l[0].Titre != "À finir : Lasagnes" {
		t.Errorf("échéances : %v %v", l, err)
	}
	marie.Htmx = true
	marie.Post("/reserves/1/nombre", map[string]string{"sens": "moins"})
	if _, p := marie.Post("/reserves/1/nombre", map[string]string{"sens": "moins"}); !strings.Contains(p, "<b>1</b>") || strings.Contains(p, "<b>0</b>") {
		t.Errorf("jamais sous 1 : %s", p)
	}
	// Fini : aux courses, une seule fois, et « Annuler » le remet.
	_, p = marie.Post("/reserves/1/fini", nil)
	if strings.Contains(p, "Lasagnes") {
		t.Error("encore là")
	}
	annuler := essai.Trouver(t, marie.EnTetes.Get("HX-Trigger"), `(/annuler/[A-Za-z0-9_-]+)`)
	if code, _ := marie.Post("/reserves/1/fini", nil); code != 404 {
		t.Errorf("deux fois : %d", code)
	}
	marie.Post(annuler, nil)
	marie.Htmx = false
	if _, p := marie.Get("/courses"); !strings.Contains(p, "Lasagnes") {
		t.Error("aux courses")
	}
	if _, p := marie.Get("/reserves"); !strings.Contains(p, "Lasagnes") {
		t.Error("annulé : remis")
	}
}
