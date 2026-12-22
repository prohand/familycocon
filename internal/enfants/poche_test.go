// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Argent de poche : un parent donne, l'enfant note une dépense (il ne peut
// pas se donner d'argent ni toucher la tirelire d'un autre) ; le
// versement automatique est fait à l'ouverture de l'espace, une seule fois.
func TestArgentDePoche(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	_, page := marie.Get("/enfants")
	idLea := essai.Trouver(t, page, `href="/enfants/enfant/(\d+)">\s*<span class="avatar grand[^"]*">[^<]*</span>\s*<b>Léa`)
	idTom := essai.Trouver(t, page, `href="/enfants/enfant/(\d+)">\s*<span class="avatar grand[^"]*">[^<]*</span>\s*<b>Tom`)

	if code, _ := marie.Post("/enfants/poche/"+idLea, map[string]string{"sens": "donner", "montant": "10", "libelle": "Anniversaire"}); code != 200 {
		t.Fatalf("donner : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idLea, map[string]string{"sens": "donner", "montant": "100"}); code != http.StatusBadRequest {
		t.Fatalf("un enfant se donne de l'argent : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idTom, map[string]string{"sens": "depenser", "montant": "1"}); code != http.StatusNotFound {
		t.Fatalf("tirelire d'un autre enfant : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idLea, map[string]string{"sens": "depenser", "montant": "2,50", "libelle": "Bonbons"}); code != 200 {
		t.Fatalf("dépense : %d", code)
	}
	_, page = lea.Get("/enfants")
	if !strings.Contains(page, "Ma tirelire") || !strings.Contains(page, "7,50") || !strings.Contains(page, "Bonbons") {
		t.Fatalf("tirelire :\n%s", page)
	}
	if strings.Contains(page, "automatique</summary>") || strings.Contains(page, "/supprimer\" hx-confirm=\"Supprimer cette ligne") {
		t.Fatal("réglages de parent montrés à l'enfant")
	}
	// Versement automatique dès aujourd'hui : une fois, même si la page
	// est ouverte deux fois.
	auj := essai.Maintenant().Format("2006-01-02")
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "3", "frequence": "semaine", "depuis": auj}); code != 200 {
		t.Fatalf("règle : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "300", "frequence": "semaine", "depuis": auj}); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("règle par un enfant : %d", code)
	}
	tom.Get("/enfants")
	_, page = tom.Get("/enfants")
	if n := strings.Count(page, "Argent de poche de la semaine"); n != 1 {
		t.Fatalf("%d versements, 1 attendu", n)
	}
	if _, page = marie.Get("/enfants"); !strings.Contains(page, "💰 3,00") {
		t.Fatalf("solde absent de la page des parents :\n%s", page)
	}
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "3", "frequence": "jour", "depuis": auj}); code != 400 {
		t.Fatalf("fréquence inconnue : %d", code)
	}
	// Le parent change le montant sans toucher à la date proposée : pas de
	// second versement aujourd'hui (avant : 4 € versés en plus).
	_, page = marie.Get("/enfants/enfant/" + idTom)
	if strings.Contains(page, `name="depuis" value="`+auj+`"`) {
		t.Fatal("date proposée = aujourd'hui alors que le versement est fait")
	}
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "4", "frequence": "semaine", "depuis": auj}); code != 200 {
		t.Fatalf("règle modifiée : %d", code)
	}
	if _, page = tom.Get("/enfants"); strings.Count(page, "Argent de poche de la semaine") != 1 {
		t.Fatal("versement refait après la modification de la règle")
	}
	// Hier : refusé.
	hier := essai.Maintenant().AddDate(0, 0, -1).Format("2006-01-02")
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "3", "frequence": "semaine", "depuis": hier}); code != 400 {
		t.Fatalf("premier versement hier accepté : %d", code)
	}
}

// Versements comptés depuis le premier : le 31 reste au 31 (ou au dernier
// jour du mois), sans glisser au 28 après février.
func TestVersementsDus(t *testing.T) {
	depuis := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	dus, prochain := versementsDus(depuis, parMois, "", "2027-05-01")
	if strings.Join(dus, " ") != "2027-01-31 2027-02-28 2027-03-31 2027-04-30" || prochain != "2027-05-31" {
		t.Fatalf("%v, prochain %s", dus, prochain)
	}
	dus, _ = versementsDus(depuis, parMois, "2027-03-31", "2027-05-01")
	if strings.Join(dus, " ") != "2027-04-30" {
		t.Fatalf("après le dernier versé : %v", dus)
	}
	dus, prochain = versementsDus(depuis, parSemaine, "2027-01-31", "2027-02-14")
	if strings.Join(dus, " ") != "2027-02-07 2027-02-14" || prochain != "2027-02-21" {
		t.Fatalf("semaine : %v, %s", dus, prochain)
	}
}

// Page « Ajouter » : « Une mission pour un enfant » est réservée aux
// parents ; un enfant ne la voit pas (avant : lien vers une page 403).
func TestAjouterMissionCacheeAuxEnfants(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if _, page := marie.Get("/ajouter"); !strings.Contains(page, `href="/enfants/missions/nouvelle"`) {
		t.Fatal("action absente pour un parent")
	}
	if _, page := lea.Get("/ajouter"); strings.Contains(page, `href="/enfants/missions/nouvelle"`) {
		t.Fatal("action montrée à un enfant")
	}
}

// Double envoi : une seule ligne dans la tirelire.
func TestPocheDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	marie.Get("/enfants")
	for range 2 {
		marie.Post("/enfants/poche/2", map[string]string{"sens": "donner", "montant": "10"})
	}
	marie.Post("/enfants/poche/2", map[string]string{"sens": "donner", "montant": "5"})
	var n int
	if err := a.DB.QueryRow("SELECT sum(montant) FROM poche").Scan(&n); err != nil || n != 1500 {
		t.Errorf("%d %v", n, err)
	}
}
