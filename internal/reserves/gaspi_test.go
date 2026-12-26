// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Jeter : un à la fois, compté avec son prix, et « Annuler » défait tout.
func TestJeterEtBilan(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	if _, p := marie.Get("/reserves/bilan"); !strings.Contains(p, "Rien pour l'instant") {
		t.Error("bilan vide")
	}
	// Prix connu des courses : 1,50 €.
	if _, err := a.DB.Exec(`INSERT INTO produits_connus (famille_id, cle, nom, rayon, emoji, compte, vu_le, prix) VALUES (1, 'yaourt', 'Yaourts', 'frais', '🥛', 1, 1, 150)`); err != nil {
		t.Fatal(err)
	}
	marie.Post("/reserves", map[string]string{"nom": "Yaourts", "lieu": "frigo", "nombre": "2"})
	marie.Post("/reserves", map[string]string{"nom": "Pain de mie", "lieu": "placard", "nombre": "1"})
	marie.Htmx = true
	if _, p := marie.Post("/reserves/1/jeter", nil); !strings.Contains(p, "<b>1</b>") || !strings.Contains(p, "Yaourts") {
		t.Errorf("un seul jeté : %s", p)
	}
	marie.Post("/reserves/1/jeter", nil)
	annuler := essai.Trouver(t, marie.EnTetes.Get("HX-Trigger"), `(/annuler/[A-Za-z0-9_-]+)`)
	if code, _ := marie.Post("/reserves/1/jeter", nil); code != 404 {
		t.Errorf("déjà parti : %d", code)
	}
	marie.Post("/reserves/2/fini", nil)
	marie.Htmx = false
	if _, p := marie.Get("/reserves/bilan"); !strings.Contains(p, "2 produits jetés") || !strings.Contains(p, "3,00") || !strings.Contains(p, "1 produit fini") || !strings.Contains(p, "jeté 2 fois") {
		t.Errorf("bilan : %s", p)
	}
	marie.Post(annuler, nil)
	if _, p := marie.Get("/reserves/bilan"); !strings.Contains(p, "1 produit jeté") || !strings.Contains(p, "1,50") {
		t.Error("annulé : plus compté")
	}
	if _, p := marie.Get("/reserves"); !strings.Contains(p, "Yaourts") {
		t.Error("annulé : remis")
	}
}

// Racheter avant la fin : une seule fois, quand le nombre choisi est atteint,
// toutes dates réunies ; le choix est retenu.
func TestRacheterAvantLaFin(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	if code, _ := marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "2", "seuil": "100"}); code != 400 {
		t.Errorf("seuil trop grand : %d", code)
	}
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "placard", "nombre": "2", "seuil": "2"})
	marie.Post("/reserves", map[string]string{"nom": "Lait", "lieu": "frigo", "nombre": "2", "seuil": "2"})
	aux := func() (n int) {
		_ = a.DB.QueryRow(`SELECT count(*) FROM produits`).Scan(&n)
		return n
	}
	moins := func(id string) { marie.Post("/reserves/"+id+"/nombre", map[string]string{"sens": "moins"}) }
	marie.Htmx = true
	if moins("1"); aux() != 0 {
		t.Error("il en reste 3 : pas encore")
	}
	if moins("2"); aux() != 1 || !strings.Contains(marie.EnTetes.Get("HX-Trigger"), "aux courses") {
		t.Error("il en reste 2 : aux courses")
	}
	// Déjà à 1 : rien ne bouge, rien de plus aux courses.
	_, _ = a.DB.Exec(`DELETE FROM produits`)
	if moins("1"); aux() != 0 {
		t.Error("ajouté sans rien retirer")
	}
	var seuil int
	if err := a.DB.QueryRow(`SELECT seuil FROM reserves_memoire WHERE cle = 'nom:lait'`).Scan(&seuil); err != nil || seuil != 2 {
		t.Errorf("retenu : %d %v", seuil, err)
	}
}

// Ouvrir un produit sur trois : les autres gardent leur date ; la date ne
// recule jamais. Congeler retire la date.
func TestOuvrirCongeler(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { courses.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Post("/reserves", map[string]string{"nom": "Crème", "lieu": "frigo", "nombre": "3", "limite": cle(20)})
	if code, _ := marie.Post("/reserves/1/ouvrir", map[string]string{"jours": "400"}); code != 400 {
		t.Errorf("jours : %d", code)
	}
	if _, p := marie.Post("/reserves/1/ouvrir", map[string]string{"jours": "3"}); !strings.Contains(p, "À finir") || !strings.Contains(p, "Ouvert aujourd&#39;hui") {
		t.Errorf("ouvert : %s", p)
	}
	l, _ := a.Q.ReservesFamille(t.Context(), 1)
	if len(l) != 2 || l[0].Limite != cle(3) || l[0].Nombre != 1 || l[1].Limite != cle(20) || l[1].Nombre != 2 || l[1].OuvertLe != "" {
		t.Fatalf("un seul ouvert : %+v", l)
	}
	marie.Post("/reserves", map[string]string{"nom": "Jambon", "lieu": "frigo", "nombre": "1", "limite": cle(1)})
	marie.Post("/reserves/3/ouvrir", map[string]string{"jours": "5"})
	if x, _ := a.Q.ReserveParID(t.Context(), donnees.ReserveParIDParams{ID: 3, FamilleID: 1}); x.Limite != cle(1) || x.OuvertLe != cle(0) {
		t.Errorf("la date ne recule pas : %+v", x)
	}
	marie.Post("/reserves/3/congeler", nil)
	x, _ := a.Q.ReserveParID(t.Context(), donnees.ReserveParIDParams{ID: 3, FamilleID: 1})
	if x.Lieu != "congelateur" || x.Limite != "" || x.CongeleLe != cle(0) || x.OuvertLe != "" {
		t.Errorf("congelé : %+v", x)
	}
	// Sorti du congélateur : plus « congelé ».
	marie.Post("/reserves/3", map[string]string{"nom": "Jambon", "lieu": "frigo", "nombre": "1"})
	if x, _ = a.Q.ReserveParID(t.Context(), donnees.ReserveParIDParams{ID: 3, FamilleID: 1}); x.CongeleLe != "" {
		t.Errorf("décongelé : %+v", x)
	}
}

// Open Food Facts : coupé par défaut ; ouvert, il ne sert qu'aux codes que
// la famille ne connaît pas, et une panne ne gêne pas.
func TestOpenFoodFacts(t *testing.T) {
	demandes, etat := 0, 200
	faux := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		demandes++
		if !strings.HasPrefix(r.URL.Path, "/api/v3/product/3") || r.Header.Get("Cookie")+r.Header.Get("Referer") != "" {
			t.Errorf("demande : %s", r.URL)
		}
		w.WriteHeader(etat)
		_, _ = w.Write([]byte(`{"product":{"brands":"Marque A, Marque B","product_name":"Spread","product_name_fr":" Pâte à  tartiner ","quantity":"400 g e"},"status":"success"}`))
	}))
	defer faux.Close()
	offAdresse, offPermettreLocal = faux.URL, true
	t.Cleanup(func() { offAdresse, offPermettreLocal = "https://world.openfoodfacts.org", false })

	ouvert := false
	brancher := func(a *appli.App) { a.Config.OpenFoodFacts = ouvert; courses.Brancher(a); Brancher(a) }
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, p := marie.Get("/reserves/code?code=3017620422003"); demandes != 0 || !strings.Contains(p, `"nom":""`) {
		t.Errorf("coupé par défaut : %d %s", demandes, p)
	}

	ouvert = true
	_, srv = essai.NouvelleApp(t, brancher)
	marie = essai.Famille(t, srv)
	if _, p := marie.Get("/reserves/nouveau"); !strings.Contains(p, "openfoodfacts.org") {
		t.Error("source écrite sur la page")
	}
	_, p := marie.Get("/reserves/code?code=3017620422003")
	if !strings.Contains(p, `"nom":"Pâte à tartiner"`) || !strings.Contains(p, `"detail":"400 g"`) || !strings.Contains(p, `"marque":"Marque A"`) || !strings.Contains(p, "Open Food Facts") {
		t.Errorf("trouvé : %s", p)
	}
	marie.Post("/reserves", map[string]string{"nom": "Pâte", "lieu": "placard", "nombre": "1", "code": "3017620422003"})
	if _, p := marie.Get("/reserves/code?code=3017620422003"); demandes != 1 || !strings.Contains(p, `"nom":"Pâte"`) || strings.Contains(p, "Open Food") {
		t.Errorf("déjà connu : %d %s", demandes, p)
	}
	for _, etat = range []int{404, 500} {
		if code, p := marie.Get("/reserves/code?code=3274080005003"); code != 200 || !strings.Contains(p, `"nom":""`) {
			t.Errorf("%d : %d %s", etat, code, p)
		}
	}
	for range 20 {
		marie.Get("/reserves/code?code=3274080005003")
	}
	if demandes > offParMinute {
		t.Errorf("trop de demandes : %d", demandes)
	}
}
