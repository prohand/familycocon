// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"net/url"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

// « Racheter quand il n'en reste que 2 », choisi sur un lot de lait : retirer
// une brique d'un autre lot (sans le choix) compte aussi.
func TestRacheterAutreLot(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "1", "seuil": "2"})
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "2"})
	marie.Post("/reserves/2/nombre", map[string]string{"sens": "moins"})
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n); err != nil || n != 1 {
		t.Errorf("il en reste 2 : %d aux courses %v", n, err)
	}
}

// Des steaks achetés aujourd'hui ne rejoignent pas ceux « Congelé le 02/03 ».
func TestRangerSansMelangerCongele(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/courses")
	marie.Post("/reserves", map[string]string{"nom": "Steak", "lieu": "congelateur", "nombre": "2"})
	if _, err := a.DB.Exec(`UPDATE reserves SET congele_le = '2026-03-02'`); err != nil {
		t.Fatal(err)
	}
	marie.Post("/courses/liste/1/produits", map[string]string{"produit": "4 steaks"})
	marie.Post("/courses/produit/1/cocher", map[string]string{"pris": "1"})
	marie.PostValeurs("/reserves/ranger", url.Values{"liste": {"1"}, "vu": {"1"}, "p": {"1"}, "lieu_1": {"congelateur"}})
	l, err := a.Q.ReservesFamille(t.Context(), 1)
	if err != nil || len(l) != 2 || l[0].Nombre != 2 || l[1].Nombre != 4 || l[1].CongeleLe != "" {
		t.Errorf("%+v %v", l, err)
	}
}

// Le dernier yaourt jeté, un autre produit ajouté (SQLite lui redonne le même
// numéro), puis « Annuler » : le yaourt revient, l'autre ne bouge pas.
func TestAnnulerJeteNumeroRepris(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Yaourt", "lieu": "frigo", "nombre": "1"})
	marie.Htmx = true
	marie.Post("/reserves/1/jeter", nil)
	annuler := essai.Trouver(t, marie.EnTetes.Get("HX-Trigger"), `(/annuler/[A-Za-z0-9_-]+)`)
	marie.Post("/reserves", map[string]string{"nom": "Beurre", "lieu": "frigo", "nombre": "1"})
	marie.Post(annuler, nil)
	l, err := a.Q.ReservesFamille(t.Context(), 1)
	if err != nil || len(l) != 2 || l[0].Nom != "Beurre" || l[0].Nombre != 1 || l[1].Nom != "Yaourt" {
		t.Errorf("%+v %v", l, err)
	}
}
