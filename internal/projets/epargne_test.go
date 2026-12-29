// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
	"familycocon/internal/suivi"
)

func TestMoisEtPourcent(t *testing.T) {
	le := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for objectif, veut := range map[string]int{"": 0, "2026-12-20": 0, "2026-12-21": 1, "2026-12-31": 1, "2027-01-05": 1, "2027-07-01": 7} {
		if n := moisJusqua(objectif, le); n != veut {
			t.Errorf("moisJusqua(%q) = %d, attendu %d", objectif, n, veut)
		}
	}
	for _, x := range [][3]int64{{0, 100, 0}, {999, 1000, 99}, {1000, 1000, 100}, {5000, 1000, 100}, {10, 0, 0}, {1, 3, 33}} {
		if n := pourcent(x[0], x[1]); n != x[2] {
			t.Errorf("pourcent(%d, %d) = %d, attendu %d", x[0], x[1], n, x[2])
		}
	}
}

func TestEpargneProjet(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		budget.Brancher(a)
		Brancher(a, suivi.Brancher(a))
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	jour := auj.Format("2006-01-02")
	operations := func() (n, depenses, revenus int64) {
		if err := a.DB.QueryRow(`SELECT count(*), coalesce(sum(CASE WHEN sens = 'depense' THEN montant END), 0),
			coalesce(sum(CASE WHEN sens = 'revenu' THEN montant END), 0) FROM operations`).Scan(&n, &depenses, &revenus); err != nil {
			t.Fatal(err)
		}
		return n, depenses, revenus
	}

	marie.Get("/projets/nouveau")
	_, page := marie.Post("/projets", map[string]string{"nom": "Bretagne", "epargne": "1000", "objectif": repetition.CleJour(repetition.AjouterMois(auj, 12))})
	id := essai.Trouver(t, page, `action="/projets/(\d+)/epargne"`)
	if !strings.Contains(page, "Encore 1\u202f000,00\u00a0€") && !strings.Contains(page, "Encore 1") || !strings.Contains(page, "par mois pendant 12 mois") {
		t.Fatalf("carte Épargne :\n%s", page)
	}
	verser := func(champs map[string]string) (int, string) {
		if champs["jour"] == "" {
			champs["jour"] = jour
		}
		return marie.Post("/projets/"+id+"/epargne", champs)
	}
	for _, x := range []map[string]string{{"montant": "0"}, {"montant": "abc"}, {"montant": "10", "jour": "hier"}, {"montant": "10", "sens": "reprendre"}} {
		if code, _ := verser(x); code != http.StatusBadRequest {
			t.Errorf("%v accepté : %d", x, code)
		}
	}
	if _, page = verser(map[string]string{"montant": "450", "budget": "commun"}); !strings.Contains(page, "45 %") || !strings.Contains(page, "au budget") {
		t.Fatalf("versement :\n%s", page)
	}
	verser(map[string]string{"montant": "450", "budget": "commun"}) // double clic
	if n, d, _ := operations(); n != 1 || d != 45000 {
		t.Errorf("budget après un versement : %d opérations, %d", n, d)
	}
	verser(map[string]string{"montant": "50", "sens": "reprendre", "budget": "perso"})
	if n, _, rev := operations(); n != 2 || rev != 5000 {
		t.Errorf("budget après une reprise : %d opérations, %d de revenus", n, rev)
	}
	if _, page = verser(map[string]string{"montant": "600"}); !strings.Contains(page, "Objectif atteint, bravo") || !strings.Contains(page, "100 %") {
		t.Fatalf("objectif atteint :\n%s", page)
	}
	if _, l := marie.Get("/projets"); !strings.Contains(l, "🐷 100 % de côté") {
		t.Error("liste : épargne absente")
	}

	// Léa voit la barre, pas les montants, et ne verse rien.
	_, page = lea.Get("/projets/" + id)
	if !strings.Contains(page, "Épargne") || !strings.Contains(page, "100 %") || strings.Contains(page, "de côté sur") || strings.Contains(page, "/epargne") || strings.Contains(page, "Voir les versements") {
		t.Fatalf("vue de l'enfant :\n%s", page)
	}
	if code, _ := lea.Post("/projets/"+id+"/epargne", map[string]string{"montant": "5", "jour": jour}); code != http.StatusForbidden {
		t.Errorf("versement d'un enfant : %d", code)
	}
	if code, _ := lea.Post("/projets/versements/1/supprimer", nil); code != http.StatusForbidden {
		t.Errorf("suppression par un enfant : %d", code)
	}
	// Léa renomme le projet : la cible reste.
	lea.Post("/projets/"+id, map[string]string{"nom": "Bretagne nord", "epargne": "1"})
	if _, page = marie.Get("/projets/" + id); !strings.Contains(page, "Bretagne nord") || !strings.Contains(page, "100 %") || !strings.Contains(page, "000,00") {
		t.Error("cible changée par un enfant")
	}

	// Supprimer un versement : l'opération du budget part avec lui.
	marie.Post("/projets/versements/1/supprimer", nil)
	if n, d, _ := operations(); n != 1 || d != 0 {
		t.Errorf("budget après suppression : %d opérations, %d", n, d)
	}
	// Le dernier versement couvre la reprise : il ne peut pas partir avant elle.
	if code, _ := marie.Post("/projets/versements/3/supprimer", nil); code != http.StatusBadRequest {
		t.Errorf("total négatif accepté : %d", code)
	}
	// Projet supprimé : le budget garde son écriture.
	marie.Post("/projets/"+id+"/supprimer", nil)
	var reste int
	_ = a.DB.QueryRow(`SELECT count(*) FROM projet_versements`).Scan(&reste)
	if n, _, _ := operations(); n != 1 || reste != 0 {
		t.Errorf("après suppression du projet : %d opérations, %d versements", n, reste)
	}

	// Enfant : épargne possible dans son projet privé, vue de lui seul.
	lea.Get("/projets/nouveau")
	_, page = lea.Post("/projets", map[string]string{"nom": "Vélo", "epargne": "80", "prive": "1"})
	id = essai.Trouver(t, page, `action="/projets/(\d+)/epargne"`)
	if _, page = lea.Post("/projets/"+id+"/epargne", map[string]string{"montant": "20", "jour": jour, "budget": "commun"}); !strings.Contains(page, "25 %") {
		t.Fatalf("épargne privée :\n%s", page)
	}
	if n, _, _ := operations(); n != 1 {
		t.Error("un enfant a écrit au budget")
	}
	if code, _ := marie.Post("/projets/"+id+"/epargne", map[string]string{"montant": "20", "jour": jour}); code != http.StatusNotFound {
		t.Errorf("projet privé d'un autre : %d", code)
	}
	// Projet partagé créé par un enfant : pas d'épargne.
	if _, page = lea.Post("/projets", map[string]string{"nom": "Cabane", "epargne": "80"}); strings.Contains(page, "🐷") {
		t.Error("enfant : épargne dans un projet partagé")
	}
}
