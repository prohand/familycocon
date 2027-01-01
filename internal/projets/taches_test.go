// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
	"familycocon/internal/taches"
)

// TestTachesProjet : la page d'un projet montre ses tâches, et on peut y en
// ajouter, les cocher et les modifier.
func TestTachesProjet(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		taches.Brancher(a)
		Brancher(a, suivi.Brancher(a))
	})
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/projets/nouveau")
	_, page := marie.Post("/projets", map[string]string{"nom": "Jardin"})
	jardin := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	_, page = marie.Post("/projets", map[string]string{"nom": "Surprise", "prive": "1"})
	surprise := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	projetDe := func(titre string) int64 {
		t.Helper()
		var id sql.NullInt64
		if err := a.DB.QueryRow("SELECT projet_id FROM taches WHERE titre = ?", titre).Scan(&id); err != nil {
			t.Fatalf("%s : %v", titre, err)
		}
		return id.Int64
	}

	// Ajout rapide : la tâche est dans le projet, et on y reste.
	code, page := marie.Post("/taches/rapide", map[string]string{"titre": "Tondre la pelouse", "depuis": "projet", "projet": jardin})
	if code != 200 || !strings.Contains(page, "Tondre la pelouse") || !strings.Contains(page, "/projets/"+jardin+"/etapes") {
		t.Fatalf("ajout rapide : %d\n%s", code, page)
	}
	id := essai.Trouver(t, page, `/taches/(\d+)/faire"`)
	if _, page = lea.Get("/projets/" + jardin); !strings.Contains(page, "Tondre la pelouse") {
		t.Fatal("tâche partagée pas montrée à un autre membre")
	}
	if _, page = marie.Get("/projets/" + surprise); strings.Contains(page, "Tondre la pelouse") {
		t.Fatal("tâche montrée dans un autre projet")
	}
	// Ajout complet, depuis un projet privé : la tâche est proposée privée.
	_, page = marie.Get("/taches/nouvelle?projet=" + surprise)
	if !strings.Contains(page, `<option value="`+surprise+`" selected>`) || !strings.Contains(page, `name="depuis" value="projet"`) {
		t.Fatalf("projet pas choisi dans le formulaire :\n%s", page)
	}
	marie.Post("/taches/rapide", map[string]string{"titre": "Commander le gâteau", "depuis": "projet", "projet": surprise})
	if _, page = marie.Get("/projets"); strings.Count(page, "1 tâche à faire") != 2 {
		t.Fatalf("nombre de tâches absent de la liste :\n%s", page)
	}
	if _, page = paul.Get("/taches"); strings.Contains(page, "gâteau") {
		t.Fatal("tâche d'un projet privé partagée")
	}
	// Le projet privé d'un autre : ni proposé, ni accepté.
	if _, page = paul.Get("/taches/nouvelle?projet=" + surprise); strings.Contains(page, "Surprise") {
		t.Fatal("projet privé d'un autre proposé")
	}
	paul.Post("/taches", map[string]string{"titre": "Curieux", "repetition": "unique", "projet": surprise})
	if projetDe("Curieux") != 0 {
		t.Fatal("tâche mise dans le projet privé d'un autre")
	}

	// Une tâche partagée, dans le projet privé de Marie : Paul la modifie sans
	// la sortir du projet, et n'en voit rien.
	marie.Post("/taches", map[string]string{"titre": "Ballons", "repetition": "unique", "projet": surprise})
	_, page = paul.Get("/taches")
	ballons := essai.Trouver(t, page, `/taches/(\d+)/faire"[^>]*Ballons`)
	if _, page = paul.Get("/taches/" + ballons + "/modifier"); strings.Contains(page, "Surprise") {
		t.Fatal("nom du projet privé montré")
	}
	paul.Post("/taches/"+ballons, map[string]string{"titre": "Ballons rouges", "repetition": "unique", "projet": "0"})
	if projetDe("Ballons rouges") == 0 {
		t.Fatal("tâche sortie d'un projet que Paul ne voit pas")
	}

	// Cocher puis décocher depuis le projet.
	if _, page = lea.Post("/taches/"+id+"/faire", map[string]string{"depuis": "projet"}); !strings.Contains(page, "✅ Faites (1)") || !strings.Contains(page, "/taches/"+id+"/defaire") {
		t.Fatalf("cochée :\n%s", page)
	}
	if _, page = lea.Post("/taches/"+id+"/defaire", map[string]string{"depuis": "projet"}); strings.Contains(page, "✅ Faites") || !strings.Contains(page, "/taches/"+id+"/faire") {
		t.Fatalf("décochée :\n%s", page)
	}
	// Faite un autre jour : toujours dans le projet.
	marie.Post("/taches/"+id+"/faire", map[string]string{"depuis": "projet"})
	if _, err := a.DB.Exec("UPDATE taches_faites SET fait_le = ?", time.Now().AddDate(0, 0, -3).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, page = lea.Get("/projets/" + jardin); !strings.Contains(page, "✅ Faites (1)") || !strings.Contains(page, "par Marie") {
		t.Fatalf("faite il y a trois jours :\n%s", page)
	}
	if _, page = paul.Get("/projets"); strings.Contains(page, "à faire") {
		t.Fatal("tâche faite encore comptée")
	}

	// Modifier : changer de projet, puis retour au projet d'où l'on vient.
	_, page = marie.Post("/taches/"+ballons, map[string]string{"titre": "Ballons", "repetition": "unique", "projet": jardin, "depuis": "projet"})
	if !strings.Contains(page, "/projets/"+surprise+"/etapes") || projetDe("Ballons") == 0 {
		t.Fatalf("retour au projet :\n%s", page)
	}
	if _, page = paul.Get("/projets/" + jardin); !strings.Contains(page, "Ballons") {
		t.Fatal("changement de projet sans effet")
	}
	// Projet supprimé : ses tâches restent.
	marie.Post("/projets/"+jardin+"/supprimer", nil)
	if projetDe("Ballons") != 0 {
		t.Fatal("la tâche garde un projet supprimé")
	}
	if _, page = paul.Get("/taches"); !strings.Contains(page, "Ballons") {
		t.Fatal("tâche perdue avec son projet")
	}
	// Module Tâches fermé : la page du projet marche, sans ce bloc.
	if _, err := a.DB.Exec("UPDATE familles SET modules = replace(modules, 'taches', '')"); err != nil {
		t.Fatal(err)
	}
	if code, page = marie.Get("/projets/" + surprise); code != 200 || strings.Contains(page, "taches-projet") {
		t.Fatalf("module fermé : %d", code)
	}
}
