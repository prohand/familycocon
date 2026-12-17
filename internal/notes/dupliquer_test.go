// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// copieLue : la copie telle qu'enregistrée (lue directement dans la base).
type copieLue struct {
	auteur                     sql.NullInt64
	texte                      string
	privee, parents, couleur   int64
	categorie                  sql.NullInt64
	epinglee, cocheesEnBas, nb int64
}

func lireCopie(t *testing.T, a *appli.App, titre string) copieLue {
	t.Helper()
	var c copieLue
	err := a.DB.QueryRow(`SELECT auteur_id, texte, privee, parents, couleur, categorie_id, epinglee, cochees_en_bas,
		(SELECT count(*) FROM notes WHERE titre = ?1) FROM notes WHERE titre = ?1`, titre).
		Scan(&c.auteur, &c.texte, &c.privee, &c.parents, &c.couleur, &c.categorie, &c.epinglee, &c.cocheesEnBas, &c.nb)
	if err != nil {
		t.Fatalf("copie « %s » : %v", titre, err)
	}
	return c
}

func idMembre(t *testing.T, a *appli.App, prenom string) int64 {
	t.Helper()
	var id int64
	if err := a.DB.QueryRow(`SELECT id FROM membres WHERE nom = ?`, prenom).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTitreCopieEtDecocher(t *testing.T) {
	if g := titreCopie("Valise", ""); g != "Valise (copie)" {
		t.Errorf("titre : %q", g)
	}
	if g := titreCopie("", "[ ] Pull\n[ ] Brosse"); g != "Pull (copie)" {
		t.Errorf("sans titre : %q", g)
	}
	if g := titreCopie(strings.Repeat("é", 80), ""); len([]rune(g)) != 80 || !strings.HasSuffix(g, " (copie)") {
		t.Errorf("titre long : %q", g)
	}
	if g := decocherTout("Avant\n- [x] Pull\n[ ] Brosse\n  [X] Chaussettes"); strings.Contains(strings.ToLower(g), "[x]") || !strings.Contains(g, "- [ ] Pull") || !strings.HasPrefix(g, "Avant\n") {
		t.Errorf("décocher : %q", g)
	}
}

// Dupliquer : copie décochée, même catégorie et réglages, sans photos ; à
// celui qui duplique ; droits de la note d'origine respectés.
func TestDupliquer(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	idMarie, idLea := idMembre(t, a, "Marie"), idMembre(t, a, "Léa")

	marie.Post("/notes/categories", map[string]string{"nom": "Voyages", "emoji": "🧳"})
	_, p := marie.Get("/notes/categories")
	voyages := essai.Trouver(t, p, `name="id" value="(\d+)"><input type="hidden" name="action" value="modifier">`)
	marie.Post("/notes", map[string]string{"titre": "Valise", "texte": "[x] Pull\n[ ] Brosse à dents", "couleur": "3", "epinglee": "1", "categorie": voyages})
	_, p = marie.Get("/notes?q=Valise")
	valise := essai.Trouver(t, p, `href="/notes/(\d+)"`)

	// Le bouton et son petit texte sur la note.
	if _, p = lea.Get("/notes/" + valise); !strings.Contains(p, `action="/notes/`+valise+`/dupliquer"`) || !strings.Contains(p, "photos et pièces jointes non copiées") {
		t.Fatalf("bouton Dupliquer absent :\n%s", p)
	}
	// Une photo dans le texte : son repère n'est pas copié.
	if _, err := a.DB.Exec(`UPDATE notes SET texte = texte || char(10) || '[photo 999]' WHERE id = ?`, valise); err != nil {
		t.Fatal(err)
	}
	// Léa (enfant) duplique la liste partagée : la copie est à elle.
	if code, p := lea.Post("/notes/"+valise+"/dupliquer", nil); code != 200 || !strings.Contains(p, "Valise (copie)") {
		t.Fatalf("dupliquer : %d\n%s", code, p)
	}
	c := lireCopie(t, a, "Valise (copie)")
	if c.auteur.Int64 != idLea || c.texte != "[ ] Pull\n[ ] Brosse à dents" || c.privee != 0 || c.parents != 0 || c.couleur != 3 ||
		c.categorie.Int64 == 0 || c.epinglee != 0 || c.cocheesEnBas != 1 || c.nb != 1 {
		t.Fatalf("copie : %+v", c)
	}
	// L'original n'a pas bougé.
	var orig string
	a.DB.QueryRow(`SELECT texte FROM notes WHERE id = ?`, valise).Scan(&orig)
	if !strings.HasPrefix(orig, "[x] Pull") {
		t.Fatalf("original changé : %q", orig)
	}

	// Note privée de Marie : Léa ne peut pas la dupliquer ; Marie obtient
	// une copie privée, à elle.
	marie.Post("/notes", map[string]string{"titre": "Cadeaux Lea", "texte": "[x] Velo", "visibilite": "privee"})
	_, p = marie.Get("/notes?voir=privees&q=Cadeaux")
	cadeaux := essai.Trouver(t, p, `href="/notes/(\d+)"`)
	if code, _ := lea.Post("/notes/"+cadeaux+"/dupliquer", nil); code != http.StatusNotFound {
		t.Fatalf("note privée dupliquée par un autre : %d", code)
	}
	marie.Post("/notes/"+cadeaux+"/dupliquer", nil)
	if c = lireCopie(t, a, "Cadeaux Lea (copie)"); c.privee != 1 || c.auteur.Int64 != idMarie || c.texte != "[ ] Velo" {
		t.Fatalf("copie privée : %+v", c)
	}
	if _, p = lea.Get("/notes"); strings.Contains(p, "Cadeaux") {
		t.Fatal("copie privée vue par un autre membre")
	}

	// Note « parents seulement » : Léa ne la voit pas, donc ne la duplique
	// pas ; la copie de Marie reste réservée aux parents.
	marie.Post("/notes", map[string]string{"titre": "Noel", "texte": "[ ] Lego", "visibilite": "parents"})
	_, p = marie.Get("/notes?q=Noel")
	noel := essai.Trouver(t, p, `href="/notes/(\d+)"`)
	if code, _ := lea.Post("/notes/"+noel+"/dupliquer", nil); code != http.StatusNotFound {
		t.Fatalf("note des parents dupliquée par un enfant : %d", code)
	}
	marie.Post("/notes/"+noel+"/dupliquer", nil)
	if c = lireCopie(t, a, "Noel (copie)"); c.parents != 1 {
		t.Fatalf("« parents seulement » perdu : %+v", c)
	}
	if _, p = lea.Get("/notes"); strings.Contains(p, "Noel") {
		t.Fatal("copie des parents vue par un enfant")
	}

	// Inconnue : introuvable.
	if code, _ := marie.Post("/notes/999999/dupliquer", nil); code != http.StatusNotFound {
		t.Fatalf("note inconnue dupliquée : %d", code)
	}
}

// Le plafond de notes de la famille est respecté.
func TestDupliquerPlafond(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/notes", map[string]string{"titre": "Liste", "texte": "[ ] a"})
	_, p := marie.Get("/notes")
	id := essai.Trouver(t, p, `href="/notes/(\d+)"`)
	if _, err := a.DB.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO notes (famille_id, titre, cree_le, modifie_le) SELECT (SELECT famille_id FROM notes WHERE id = ?), 'x', 0, 0 FROM n`, notesMax, id); err != nil {
		t.Fatal(err)
	}
	if code, _ := marie.Post("/notes/"+id+"/dupliquer", nil); code != http.StatusBadRequest {
		t.Fatalf("plafond dépassé : %d", code)
	}
}
