// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func brancherAvecAgenda(a *appli.App) {
	Brancher(a)
	agenda.Brancher(a)
}

// Tour de rôle et absences, sans base : A, B, C.
func TestTourAvecAbsences(t *testing.T) {
	tour := []*donnees.Membre{{ID: 1, Nom: "A"}, {ID: 2, Nom: "B"}, {ID: 3, Nom: "C"}}
	abs := func(ids ...int64) appli.Absences {
		var l appli.Absences
		for _, id := range ids {
			l = append(l, donnees.Absence{MembreID: id, Du: "2026-12-12", Au: "2026-12-15"})
		}
		return l
	}
	for _, x := range []struct {
		nom          string
		s            tours
		numero       int64
		jour         string
		qui, suivant string
		crans        int64
	}{
		{"personne d'absent", tours{}, 0, "2026-12-13", "A", "B", 1},
		{"A absent", tours{abs: abs(1)}, 0, "2026-12-13", "B", "C", 2},
		{"premier jour", tours{abs: abs(1)}, 0, "2026-12-12", "B", "C", 2},
		{"dernier jour", tours{abs: abs(1)}, 0, "2026-12-15", "B", "C", 2},
		{"de retour", tours{abs: abs(1)}, 0, "2026-12-16", "A", "B", 1},
		{"le tour des autres ne bouge pas", tours{abs: abs(1)}, 1, "2026-12-13", "B", "C", 1},
		{"C passe : A est sauté", tours{abs: abs(1)}, 2, "2026-12-13", "C", "B", 2},
		{"deux absents", tours{abs: abs(1, 2)}, 0, "2026-12-13", "C", "", 0},
		{"tous absents", tours{abs: abs(1, 2, 3)}, 0, "2026-12-13", "A", "", 0},
	} {
		qui, _, _ := x.s.place(9, tour, x.numero, x.jour)
		if qui.Nom != x.qui {
			t.Errorf("%s : %s, attendu %s", x.nom, qui.Nom, x.qui)
		}
		s, crans := x.s.suivant(9, tour, x.numero, x.jour)
		if (s == nil && x.suivant != "") || (s != nil && s.Nom != x.suivant) || crans != x.crans {
			t.Errorf("%s : suivant %v (%d crans), attendu %q (%d)", x.nom, s, crans, x.suivant, x.crans)
		}
		// Une fois passé, c'est bien au suivant annoncé.
		if s != nil {
			apres := tours{abs: x.s.abs, dec: decalages{}}
			apres.dec.passer(9, x.numero, crans)
			if q, _, _ := apres.place(9, tour, x.numero, x.jour); q.ID != s.ID {
				t.Errorf("%s : après le passage, %s au lieu de %s", x.nom, q.Nom, s.Nom)
			}
		}
	}
}

// Dans l'appli : celui dont c'est le tour s'absente, la tâche va au suivant
// (page, agenda), « Passer à » saute l'absent, et tout revient à son retour.
func TestAbsenceDansListe(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancherAvecAgenda)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	essai.Enfant(t, srv, marie, "Tom")
	marie.Get("/taches/nouvelle")
	if code, _ := marie.PostValeurs("/taches", map[string][]string{"titre": {"Débarrasser"}, "repetition": {"jour"}, "assigne": {"tour"},
		"tour": {"1", "2", "3"}}); code != 200 {
		t.Fatalf("créer : %d", code)
	}
	var tour string
	a.DB.QueryRow("SELECT tour FROM taches").Scan(&tour)
	if tour == "" {
		t.Fatal("la tâche n'est pas à tour de rôle")
	}
	noms := map[string]string{"1": "Marie", "2": "Léa", "3": "Tom"}
	ordre := strings.Split(tour, ",")
	_, p := marie.Get("/taches")
	actuel := essai.Trouver(t, p, `<small>(Marie|Léa|Tom) 🔄`)
	i := 0
	for noms[ordre[i]] != actuel {
		i++
	}
	suivant, troisieme := noms[ordre[(i+1)%3]], noms[ordre[(i+2)%3]]
	auj := repetition.CleJour(essai.Maintenant())
	marie.Get("/agenda/absences")
	if code, p := marie.Post("/agenda/absences", map[string]string{"membre": ordre[i], "du": auj, "motif": "colonie"}); code != 200 || !strings.Contains(p, "en ce moment") {
		t.Fatalf("absence : %d\n%s", code, p)
	}
	_, p = marie.Get("/taches")
	if !strings.Contains(p, suivant+" 🔄 (🧳 "+actuel+" n&#39;est pas là)") && !strings.Contains(p, suivant+" 🔄 (🧳 "+actuel+" n'est pas là)") {
		t.Fatalf("remplacement de %s par %s absent :\n%s", actuel, suivant, p)
	}
	if !strings.Contains(p, "Passer le tour à "+troisieme) {
		t.Fatalf("« Passer à » doit proposer %s", troisieme)
	}
	_, p = marie.Get("/agenda")
	if !strings.Contains(p, "🧳 sans "+actuel) {
		t.Fatal("absence non montrée dans l'agenda")
	}
	// Passer : deux crans (l'absent est sauté).
	idSuivant := ordre[(i+1)%3]
	marie.Htmx = true
	if code, p := marie.Post("/taches/1/passer", map[string]string{"de": idSuivant}); code != 200 || !strings.Contains(p, troisieme+" 🔄") {
		t.Fatalf("passer : %d\n%s", code, p)
	}
	var crans int
	a.DB.QueryRow("SELECT crans FROM taches_tours_passes").Scan(&crans)
	if crans != 2 {
		t.Fatalf("crans : %d", crans)
	}
	// Les deux autres absents aussi : personne à qui passer.
	for _, id := range []string{ordre[(i+1)%3]} {
		marie.Post("/agenda/absences", map[string]string{"membre": id, "du": auj})
	}
	if code, _ := marie.Post("/taches/1/passer", map[string]string{"de": ordre[(i+2)%3]}); code != http.StatusBadRequest {
		t.Fatalf("passer sans personne : %d", code)
	}
}

// Corbeille : une tâche supprimée revient avec ses sous-tâches ; privée,
// elle n'est montrée qu'à son créateur ; effacée, son contenu part.
func TestTacheCorbeille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Ranger le grenier", "description": "cartons du fond", "etapes": "Trier\nJeter", "repetition": "", "assigne": "3"})
	lea.Get("/taches/nouvelle")
	lea.Post("/taches", map[string]string{"titre": "Cahier secret", "repetition": "", "visibilite": "privee"})
	marie.Post("/taches/1/commentaires", map[string]string{"texte": "Il manque des sacs"})
	compte := func(q string) (n int) {
		t.Helper()
		if err := a.DB.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if compte("SELECT count(*) FROM taches_etapes") != 2 || compte("SELECT count(*) FROM taches_commentaires") != 1 {
		t.Fatal("préparation")
	}
	marie.Post("/taches/1/supprimer", nil)
	lea.Get("/taches")
	lea.Post("/taches/2/supprimer", nil)
	if compte("SELECT count(*) FROM taches WHERE active = 1") != 0 {
		t.Fatal("tâches encore actives")
	}
	_, pm := paul.Get("/corbeille")
	_, pl := lea.Get("/corbeille")
	if !strings.Contains(pm, "Ranger le grenier") || strings.Contains(pm, "Cahier secret") {
		t.Fatal("corbeille d'un parent")
	}
	if strings.Contains(pl, "Ranger le grenier") || !strings.Contains(pl, "Cahier secret") {
		t.Fatal("corbeille de Léa")
	}
	// Une pièce jointe d'une tâche à la corbeille n'est pas orpheline.
	if _, err := a.DB.Exec("INSERT INTO pieces_jointes (famille_id, module, objet_id, nom, type, taille, fichier, cree_le) VALUES (1, 'taches', 1, 'a.pdf', 'application/pdf', 1, 'a', 1)"); err != nil {
		t.Fatal(err)
	}
	if l, err := a.Q.JointsOrphelins(t.Context()); err != nil || len(l) != 0 {
		t.Fatalf("pièce orpheline : %v %v", l, err)
	}
	le := essai.Trouver(t, pm, `action="/corbeille/1/remettre">.*?name="le" value="(\d+)"`)
	// Léa ne peut pas remettre ce qu'elle ne voit pas.
	if code, _ := lea.Post("/corbeille/1/remettre", map[string]string{"le": le}); code != http.StatusNotFound {
		t.Fatalf("remise par Léa : %d", code)
	}
	// Paul (n° 3), à qui elle était confiée, est parti entre-temps.
	marie.Get("/famille")
	marie.Post("/famille/membres/3/retirer", nil)
	if code, p := marie.Post("/corbeille/1/remettre", map[string]string{"le": le}); code != 200 || !strings.Contains(p, "Ranger le grenier") || !strings.Contains(p, "0/2") {
		t.Fatalf("remettre : %d\n%s", code, p)
	}
	if compte("SELECT count(*) FROM taches WHERE id = 1 AND active = 1 AND assigne_a IS NULL") != 1 || compte("SELECT count(*) FROM corbeille WHERE genre = 'taches'") != 1 {
		t.Fatal("tâche mal remise")
	}
	// De nouveau supprimée, puis effacée pour de bon.
	marie.Post("/taches/1/supprimer", nil)
	_, pm = marie.Get("/corbeille")
	le = essai.Trouver(t, pm, `/effacer".*?name="le" value="(\d+)"`)
	var id int64
	a.DB.QueryRow("SELECT id FROM corbeille WHERE objet_id = 1").Scan(&id)
	if code, _ := marie.Post("/corbeille/"+strconv.FormatInt(id, 10)+"/effacer", map[string]string{"le": le}); code != 200 {
		t.Fatalf("effacer : %d", code)
	}
	if compte("SELECT count(*) FROM taches_etapes") != 0 || compte("SELECT count(*) FROM taches_commentaires") != 0 ||
		compte("SELECT count(*) FROM taches WHERE id = 1 AND description = ''") != 1 {
		t.Fatal("contenu gardé après l'effacement")
	}
	if l, _ := a.Q.JointsOrphelins(t.Context()); len(l) != 1 {
		t.Fatal("la pièce jointe doit partir au ménage")
	}
	// Léa quitte la famille : sa tâche privée quitte la corbeille.
	marie.Get("/famille")
	marie.Post("/famille/membres/2/retirer", nil)
	if compte("SELECT count(*) FROM corbeille") != 0 {
		t.Fatal("tâche privée d'un membre parti encore à la corbeille")
	}
}

// Recherche : sous-tâches et commentaires, sans montrer ce qui est privé.
func TestRechercheProfonde(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Vacances", "etapes": "Acheter la crème solaire", "repetition": ""})
	marie.Post("/taches/1/commentaires", map[string]string{"texte": "Le parasol est cassé"})
	marie.Post("/taches", map[string]string{"titre": "Surprise", "etapes": "Commander le vélo", "repetition": "", "visibilite": "privee"})
	if _, p := marie.Get("/chercher?q=creme"); !strings.Contains(p, "☑️ Acheter la crème solaire") {
		t.Fatalf("sous-tâche introuvable :\n%s", p)
	}
	if _, p := lea.Get("/chercher?q=parasol"); !strings.Contains(p, "💬 Le parasol est cassé") || !strings.Contains(p, "/taches/1/commentaires") {
		t.Fatal("commentaire introuvable")
	}
	if _, p := marie.Get("/chercher?q=velo"); !strings.Contains(p, "Surprise") {
		t.Fatal("sa tâche privée")
	}
	if _, p := lea.Get("/chercher?q=velo"); strings.Contains(p, "Surprise") || strings.Contains(p, "Commander") {
		t.Fatal("sous-tâche d'une tâche privée montrée à Léa")
	}
}
