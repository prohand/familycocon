// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// famillePourMissions : Marie (parent), Léa (enfant) et les missions
// demandées pour Léa (chaque jour) ; renvoie l'id de Léa et ceux des missions.
func famillePourMissions(t *testing.T, titres ...string) (*appli.App, *essai.Navigateur, *essai.Navigateur, string, []string) {
	t.Helper()
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	var idLea int64
	if err := a.DB.QueryRow(`SELECT id FROM membres WHERE nom = 'Léa'`).Scan(&idLea); err != nil {
		t.Fatal(err)
	}
	marie.Get("/enfants/missions/nouvelle")
	var ids []string
	for _, titre := range titres {
		marie.Post("/enfants/missions", map[string]string{"enfant": strconv.FormatInt(idLea, 10), "titre": titre, "etoiles": "1", "categorie": "menage", "repetition": "jour"})
		var id int64
		if err := a.DB.QueryRow(`SELECT id FROM missions WHERE titre = ?`, titre).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	lea.Get("/enfants")
	return a, marie, lea, strconv.FormatInt(idLea, 10), ids
}

func compter(t *testing.T, a *appli.App, requete string, args ...any) int {
	t.Helper()
	var n int
	if err := a.DB.QueryRow(requete, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// « Tout valider » ne valide que les missions affichées : une mission
// cochée après l'affichage attend.
func TestToutValiderSeulementAffichees(t *testing.T) {
	a, marie, lea, _, ids := famillePourMissions(t, "Table", "Lit", "Chambre")
	lea.Post("/enfants/missions/"+ids[0]+"/faire", nil)
	lea.Post("/enfants/missions/"+ids[1]+"/faire", nil)
	_, page := marie.Get("/enfants")
	vues := url.Values{}
	for _, m := range regexp.MustCompile(`name="id" value="(\d+-\d+)"`).FindAllStringSubmatch(page, -1) {
		vues.Add("id", m[1])
	}
	lea.Post("/enfants/missions/"+ids[2]+"/faire", nil) // après l'affichage
	if code, _ := marie.PostValeurs("/enfants/validations/tout", vues); code != 200 {
		t.Fatalf("tout valider : %d", code)
	}
	if n := compter(t, a, `SELECT count(*) FROM missions_faites WHERE etat = 'validee'`); n != 2 {
		t.Fatalf("%d missions validées (attendu 2)", n)
	}
	if n := compter(t, a, `SELECT count(*) FROM missions_faites WHERE etat = 'attente' AND mission_id = ?`, ids[2]); n != 1 {
		t.Fatal("la mission cochée après l'affichage a été validée")
	}
}

// Coche annulée puis coche d'une autre mission (même numéro de coche) : le
// bouton « Valider » affiché pour la première ne valide pas la seconde.
func TestValiderVisePlusLaMission(t *testing.T) {
	a, marie, lea, _, ids := famillePourMissions(t, "Table", "Vaisselle")
	lea.Post("/enfants/missions/"+ids[0]+"/faire", nil)
	_, page := marie.Get("/enfants")
	bouton := essai.Trouver(t, page, `(/enfants/validations/\d+/valider\?mission=\d+)`)
	lea.Post("/enfants/missions/"+ids[0]+"/annuler", nil)
	lea.Post("/enfants/missions/"+ids[1]+"/faire", nil)
	if code, _ := marie.Post(bouton, nil); code != http.StatusConflict {
		t.Fatalf("validation de la mauvaise mission : %d", code)
	}
	if n := compter(t, a, `SELECT count(*) FROM missions_faites WHERE etat = 'attente' AND mission_id = ?`, ids[1]); n != 1 {
		t.Fatal("la vaisselle n'attend plus sa validation")
	}
	// Sans la mission : refusé aussi.
	id := essai.Trouver(t, bouton, `validations/(\d+)/`)
	if code, _ := marie.Post("/enfants/validations/"+id+"/valider", nil); code != http.StatusConflict {
		t.Fatalf("validation sans la mission : %d", code)
	}
}

// Bonus envoyé plusieurs fois en même temps : donné une seule fois.
func TestBonusSimultanes(t *testing.T) {
	a, marie, _, idLea, _ := famillePourMissions(t)
	marie.Get("/enfants/enfant/" + idLea)
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			marie.Post("/enfants/enfant/"+idLea+"/bonus", map[string]string{"etoiles": "3", "motif": "Bravo"})
		}()
	}
	wg.Wait()
	if n := compter(t, a, `SELECT count(*) FROM etoiles_bonus`); n != 1 {
		t.Fatalf("%d bonus enregistrés au lieu d'un", n)
	}
}

// Enfant retiré de la famille : plus rien de lui « à valider ».
func TestDepartEnfant(t *testing.T) {
	a, marie, lea, idLea, ids := famillePourMissions(t, "Table")
	marie.Get("/enfants/enfant/" + idLea)
	marie.Post("/enfants/enfant/"+idLea+"/bonus", map[string]string{"etoiles": "5", "motif": "Bravo"})
	marie.Get("/enfants/recompenses/nouvelle")
	marie.Post("/enfants/recompenses", map[string]string{"titre": "Glace", "prix": "5", "emoji": "🍦"})
	_, page := lea.Get("/enfants")
	lea.Post("/enfants/recompenses/"+essai.Trouver(t, page, `/enfants/recompenses/(\d+)/demander`)+"/demander", nil)
	lea.Post("/enfants/missions/"+ids[0]+"/faire", nil)
	if n := compter(t, a, `SELECT count(*) FROM echanges WHERE etat = 'attente'`); n != 1 {
		t.Fatalf("demande de récompense : %d", n)
	}
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/membres/"+idLea+"/retirer", nil); code != 200 {
		t.Fatalf("retrait de Léa : %d", code)
	}
	if n := compter(t, a, `SELECT count(*) FROM missions_faites WHERE etat = 'attente'`); n != 0 {
		t.Fatalf("%d missions de Léa encore à valider", n)
	}
	if n := compter(t, a, `SELECT count(*) FROM echanges WHERE etat = 'attente'`); n != 0 {
		t.Fatalf("%d demandes de Léa encore à valider", n)
	}
	if n := compter(t, a, `SELECT count(*) FROM missions WHERE active = 1`); n != 0 {
		t.Fatalf("%d missions de Léa encore actives", n)
	}
}
