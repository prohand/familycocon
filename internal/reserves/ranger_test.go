// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

func TestRangerLesCourses(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	marie.Get("/courses")
	for _, p := range []string{"3 lasagnes surgelées", "500 g farine", "savon", "lait"} {
		marie.Post("/courses/liste/1/produits", map[string]string{"produit": p})
	}
	for _, id := range []string{"1", "2", "3"} {
		marie.Post("/courses/produit/"+id+"/cocher", map[string]string{"pris": "1"})
	}
	if _, p := marie.Get("/courses"); !strings.Contains(p, "Ranger 3 produits") {
		t.Fatal("bouton Ranger")
	}
	_, p := marie.Get("/reserves/ranger?liste=1")
	if !strings.Contains(p, `name="p" value="2" checked`) || strings.Contains(p, `name="p" value="3" checked`) || strings.Contains(p, `name="vu" value="4"`) {
		t.Error("cochés d'office : ce qui se garde ; pas le savon ; pas ce qui reste à prendre")
	}
	f := url.Values{"liste": {"1"}, "vu": {"1", "2", "3", "4"}, "p": {"1", "2", "4"}, "lieu_1": {"congelateur"}, "lieu_2": {"cave"}, "lieu_4": {"frigo"}, "limite_1": {"pas une date"}}
	if code, _ := marie.PostValeurs("/reserves/ranger", f); code != 400 {
		t.Errorf("date invalide acceptée : %d", code)
	}
	f.Set("limite_1", "2027-03-01")
	marie.PostValeurs("/reserves/ranger", f)
	marie.PostValeurs("/reserves/ranger", f) // double clic
	l, _ := a.Q.ReservesFamille(t.Context(), 1)
	if len(l) != 2 || l[0].Nombre != 3 || l[0].Limite != "2027-03-01" || l[1].Nombre != 1 || l[1].Detail != "500 g" || l[1].Lieu != "cave" {
		t.Fatalf("réserves : %+v", l)
	}
	if _, p := marie.Get("/courses"); strings.Contains(p, "🧊 Ranger") || !strings.Contains(p, "Lasagnes") {
		t.Error("rangés : plus proposés, toujours sur la liste pour le budget")
	}
	// Racheté : de nouveau à ranger, au même endroit, sur la même ligne.
	marie.Post("/courses/produit/2/cocher", map[string]string{"pris": "0"})
	marie.Post("/courses/produit/2/cocher", map[string]string{"pris": "1"})
	if _, p := marie.Get("/reserves/ranger?liste=1"); !strings.Contains(p, `value="cave" selected`) {
		t.Error("endroit retenu")
	}
	marie.PostValeurs("/reserves/ranger", url.Values{"liste": {"1"}, "vu": {"2"}, "p": {"2"}, "lieu_2": {"cave"}})
	if l, _ = a.Q.ReservesFamille(t.Context(), 1); len(l) != 2 || l[1].Nombre != 2 {
		t.Errorf("même produit : ajouté à la même ligne : %+v", l)
	}
	if code, _ := marie.Get("/reserves/ranger?liste=99"); code != 404 {
		t.Errorf("liste inconnue : %d", code)
	}
}

func TestCodeBarres(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	if _, p := marie.Get("/reserves/code?code=036000291452"); !strings.Contains(p, `"code":"0036000291452","nom":""`) {
		t.Fatalf("première fois : %s", p)
	}
	marie.Get("/reserves/nouveau")
	marie.Post("/reserves", map[string]string{"nom": "Mouchoirs", "lieu": "cave", "nombre": "2", "detail": "boîte", "code": "036000291452"})
	if _, p := marie.Get("/reserves/code?code=0036000291452"); !strings.Contains(p, `"nom":"Mouchoirs","lieu":"cave","detail":"boîte"`) {
		t.Errorf("retenu : %s", p)
	}
	if _, p := marie.Get("/reserves/code?code=https://exemple.fr"); !strings.Contains(p, `"code":""`) {
		t.Errorf("QR code : %s", p)
	}
}
