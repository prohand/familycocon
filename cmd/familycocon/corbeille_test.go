// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// La corbeille de 30 jours, avec tous les modules branchés : ce qu'on remet
// doit être exactement ce qu'on a supprimé.

const tousModules = "courses,agenda,taches,menus,budget,notes,contacts,prestataires,vehicules,animaux"

type banc struct {
	t     *testing.T
	a     *appli.App
	marie *essai.Navigateur
	lea   *essai.Navigateur
	parID map[string]int64 // prénom → id
}

func nouveauBanc(t *testing.T) *banc {
	t.Helper()
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { _ = brancherModules(a) })
	b := &banc{t: t, a: a, marie: essai.Famille(t, srv), parID: map[string]int64{}}
	b.lea = essai.Enfant(t, srv, b.marie, "Léa")
	b.sql(`UPDATE familles SET modules = ?`, tousModules)
	rows, err := a.DB.Query(`SELECT nom, id FROM membres`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		var id int64
		_ = rows.Scan(&n, &id)
		b.parID[n] = id
	}
	return b
}

func (b *banc) sql(req string, args ...any) {
	b.t.Helper()
	if _, err := b.a.DB.Exec(req, args...); err != nil {
		b.t.Fatalf("%s : %v", req, err)
	}
}

func (b *banc) un(req string, args ...any) string {
	b.t.Helper()
	var s sql.NullString
	if err := b.a.DB.QueryRow(req, args...).Scan(&s); err != nil {
		b.t.Fatalf("%s : %v", req, err)
	}
	if !s.Valid {
		return "NULL"
	}
	return s.String
}

// etat : toutes les lignes de ces tables, triées.
func (b *banc) etat(tables ...string) string {
	b.t.Helper()
	var out []string
	for _, tb := range tables {
		rows, err := b.a.DB.Query(`SELECT * FROM ` + tb)
		if err != nil {
			b.t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			v, p := make([]any, len(cols)), make([]any, len(cols))
			for i := range v {
				p[i] = &v[i]
			}
			if err := rows.Scan(p...); err != nil {
				b.t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%s %#v", tb, v))
		}
		rows.Close()
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func (b *banc) jeter(n *essai.Navigateur, url string) {
	b.t.Helper()
	n.Get("/moi")
	if code, page := n.Post(url+"/supprimer", nil); code != 200 {
		b.t.Fatalf("%s : %d %.200s", url, code, page)
	}
}

var reCorbeille = regexp.MustCompile(`action="/corbeille/(\d+)/remettre">.*?name="le" value="(\d+)"`)

// action : remettre ou effacer le premier élément de la corbeille vue par n.
func (b *banc) action(n *essai.Navigateur, quoi string) (int, string) {
	b.t.Helper()
	_, page := n.Get("/corbeille")
	m := reCorbeille.FindStringSubmatch(page)
	if m == nil {
		b.t.Fatalf("corbeille vide : %s", page)
	}
	return n.Post("/corbeille/"+m[1]+"/"+quoi, map[string]string{"le": m[2]})
}

func (b *banc) fichier(nom string) string {
	b.t.Helper()
	d := filepath.Join(b.a.DossierPieces(), "1")
	_ = os.MkdirAll(d, 0o750)
	p := filepath.Join(d, nom)
	if err := os.WriteFile(p, []byte("x"), 0o640); err != nil {
		b.t.Fatal(err)
	}
	vieux := time.Now().Add(-72 * time.Hour)
	_ = os.Chtimes(p, vieux, vieux)
	return p
}

func present(p string) bool { _, err := os.Stat(p); return err == nil }

func TestCorbeilleVehicule(t *testing.T) {
	b := nouveauBanc(t)
	m := b.parID["Marie"]
	b.sql(`INSERT INTO contacts (id, famille_id, nom, cree_le, modifie_le) VALUES (4, 1, 'Garage', 50, 50)`)
	b.sql(`INSERT INTO vehicules (id, famille_id, nom, kilometrage, cree_le, garage_id, budget_perso_de) VALUES (7, 1, 'Zoé', 1200, 100, 4, 0), (3, 1, 'Autre', 5, 90, NULL, 0)`)
	b.sql(`INSERT INTO operations (id, famille_id, sens, montant, categorie, jour, cree_le) VALUES (20, 1, 'depense', 500, 'auto', '2026-01-02', 11), (21, 1, 'depense', 600, 'auto', '2026-01-02', 12)`)
	b.sql(`INSERT INTO carnet (id, famille_id, module, objet_id, jour, libelle, montant, cree_par, cree_le, operation_id, litres) VALUES
		(30, 1, 'vehicules', 7, '2026-01-02', 'Plein', 500, ?, 1, 20, 3500), (31, 1, 'vehicules', 7, '2026-01-03', 'Pneu "neuf"', 600, ?, 2, 21, 0), (32, 1, 'vehicules', 3, '2026-01-03', 'Autre', 1, NULL, 2, NULL, 0)`, m, m)
	b.sql(`INSERT INTO echeances (id, famille_id, module, objet_id, libelle, jour, cree_le) VALUES (40, 1, 'vehicules', 7, 'CT', '2027-01-01', 1), (41, 1, 'animaux', 7, 'Vaccin', '2027-01-01', 1)`)
	b.sql(`INSERT INTO pieces (id, famille_id, carnet_id, fichier, taille, cree_le) VALUES (50, 1, 30, 'ticket.jpg', 1, 1)`)
	b.sql(`INSERT INTO pieces_jointes (id, famille_id, module, objet_id, nom, type, taille, fichier, cree_le) VALUES
		(60, 1, 'vehicules', 7, 'cg.pdf', 'application/pdf', 1, 'cg.pdf', 1), (61, 1, 'carnet', 31, 'f.pdf', 'application/pdf', 1, 'f.pdf', 1), (62, 1, 'notes', 7, 'n.pdf', 'application/pdf', 1, 'n.pdf', 1)`)
	b.sql(`INSERT INTO notes (id, famille_id, texte, cree_le, modifie_le) VALUES (7, 1, 'x', 1, 1)`)
	ticket, cg := b.fichier("ticket.jpg"), b.fichier("cg.pdf")
	tables := []string{"vehicules", "carnet", "echeances", "pieces", "pieces_jointes", "operations", "notes"}
	avant := b.etat(tables...)

	b.jeter(b.marie, "/vehicules/7")
	if s := b.un(`SELECT (SELECT count(*) FROM vehicules) || ' ' || (SELECT count(*) FROM carnet) || ' ' || (SELECT count(*) FROM echeances) || ' ' || (SELECT count(*) FROM pieces) || ' ' || (SELECT count(*) FROM pieces_jointes) || ' ' || (SELECT count(*) FROM operations)`); s != "1 1 1 0 1 2" {
		t.Fatalf("après suppression : %s", s)
	}
	// Le ménage ne touche pas à ses fichiers.
	b.a.Menage(context.Background())
	b.a.EffacerJointsOrphelins(context.Background())
	if !present(ticket) || !present(cg) {
		t.Fatal("fichier de la corbeille effacé par le ménage")
	}
	// Un enfant ne voit rien et ne remet rien.
	if _, p := b.lea.Get("/corbeille"); strings.Contains(p, "Zoé") || !strings.Contains(p, "vide") {
		t.Fatal("véhicule montré à un enfant dans la corbeille")
	}
	le := b.un(`SELECT supprime_le FROM corbeille`)
	for _, quoi := range []string{"remettre", "effacer"} {
		if code, _ := b.lea.Post("/corbeille/1/"+quoi, map[string]string{"le": le}); code != http.StatusNotFound {
			t.Fatalf("%s par un enfant : %d", quoi, code)
		}
		if code, _ := b.marie.Post("/corbeille/1/"+quoi, map[string]string{"le": "12"}); code != http.StatusNotFound {
			t.Fatalf("%s avec une mauvaise date : %d", quoi, code)
		}
	}
	if code, p := b.action(b.marie, "remettre"); code != 200 || !strings.Contains(p, "Zoé") {
		t.Fatalf("remettre : %d", code)
	}
	if apres := b.etat(tables...); apres != avant {
		t.Errorf("différent après la remise :\n%s\n--- avant :\n%s", apres, avant)
	}
	if b.un(`SELECT count(*) FROM corbeille`) != "0" || b.un(`SELECT count(*) FROM corbeille_fichiers`) != "0" {
		t.Error("corbeille pas vidée après la remise")
	}

	// Numéros pris entre-temps, opération effacée du budget, garage remplacé
	// par un autre contact du même numéro.
	b.jeter(b.marie, "/vehicules/7")
	b.sql(`DELETE FROM operations WHERE id = 20`)
	b.sql(`DELETE FROM contacts WHERE id = 4`)
	b.sql(`INSERT INTO contacts (id, famille_id, nom, cree_le, modifie_le) VALUES (4, 1, 'Mamie', 99, 99)`)
	b.sql(`INSERT INTO vehicules (id, famille_id, nom, cree_le) VALUES (7, 1, 'Neuve', 500)`)
	b.sql(`INSERT INTO carnet (id, famille_id, module, objet_id, jour, libelle, cree_le) VALUES (30, 1, 'vehicules', 7, '2026-05-05', 'À la neuve', 9)`)
	if code, _ := b.action(b.marie, "remettre"); code != 200 {
		t.Fatalf("remettre : %d", code)
	}
	id := b.un(`SELECT id FROM vehicules WHERE nom = 'Zoé'`)
	if id == "7" || b.un(`SELECT garage_id FROM vehicules WHERE id = ?`, id) != "NULL" {
		t.Errorf("véhicule %s, garage %s", id, b.un(`SELECT garage_id FROM vehicules WHERE id = ?`, id))
	}
	if s := b.un(`SELECT group_concat(libelle || coalesce(operation_id, '-'), ',') FROM (SELECT * FROM carnet WHERE objet_id = ? ORDER BY jour)`, id); s != `Plein-,Pneu "neuf"21` {
		t.Errorf("carnet remis : %s", s)
	}
	if b.un(`SELECT count(*) FROM carnet WHERE objet_id = 7`) != "1" {
		t.Error("carnet de l'autre véhicule touché")
	}
	if b.un(`SELECT c.libelle FROM pieces p JOIN carnet c ON c.id = p.carnet_id`) != "Plein" ||
		b.un(`SELECT c.libelle FROM pieces_jointes j JOIN carnet c ON c.id = j.objet_id WHERE j.module = 'carnet'`) != `Pneu "neuf"` {
		t.Error("photo ou document sur la mauvaise ligne")
	}
}

func TestCorbeilleContactEtEvenement(t *testing.T) {
	b := nouveauBanc(t)
	m, l := b.parID["Marie"], b.parID["Léa"]
	b.sql(`INSERT INTO contacts (id, famille_id, nom, pro, cree_le, modifie_le) VALUES (4, 1, 'Dr Dupont', 1, 50, 50)`)
	b.sql(`INSERT INTO evenements (id, famille_id, titre, debut, fin, cree_par, cree_le, repetition, conducteur_id) VALUES (8, 1, 'Dentiste', 1800000000, 1800003600, ?, 60, 'semaine', ?), (9, 1, 'Fête', 1800000000, 1800003600, ?, 61, '', NULL)`, l, m, m)
	b.sql(`INSERT INTO evenements_membres VALUES (8, ?), (8, ?), (9, ?)`, m, l, m)
	b.sql(`INSERT INTO evenements_contacts (evenement_id, contact_id) VALUES (8, 4), (9, 4)`)
	b.sql(`INSERT INTO evenements_exceptions (evenement_id, jour) VALUES (8, '2027-01-22')`)
	b.sql(`INSERT INTO evenements_rappels VALUES (8, 1800000000, 1799990000)`)
	b.sql(`INSERT INTO vehicules (id, famille_id, nom, cree_le, garage_id, assureur_id) VALUES (1, 1, 'Zoé', 1, 4, 4)`)
	b.sql(`INSERT INTO animaux (id, famille_id, nom, cree_le, veterinaire_id) VALUES (1, 1, 'Félix', 1, 4)`)
	b.sql(`INSERT INTO carnet (id, famille_id, module, objet_id, jour, libelle, cree_le) VALUES (30, 1, 'prestataires', 4, '2026-01-02', 'Détartrage', 1)`)
	tables := []string{"contacts", "evenements", "evenements_membres", "evenements_contacts", "evenements_exceptions", "evenements_rappels", "vehicules", "animaux", "carnet"}
	avant := b.etat(tables...)

	b.jeter(b.marie, "/contacts/4")
	if b.un(`SELECT count(*) FROM carnet`) != "0" || b.un(`SELECT garage_id FROM vehicules`) != "NULL" {
		t.Fatal("contact mal supprimé")
	}
	if code, p := b.action(b.marie, "remettre"); code != 200 || !strings.Contains(p, "Dr Dupont") {
		t.Fatalf("contact : %d", code)
	}
	if apres := b.etat(tables...); apres != avant {
		t.Errorf("contact, différent après la remise :\n%s\n--- avant :\n%s", apres, avant)
	}

	b.jeter(b.marie, "/agenda/8")
	if s := b.un(`SELECT (SELECT count(*) FROM evenements_membres) || (SELECT count(*) FROM evenements_exceptions)`); s != "10" {
		t.Fatalf("événement mal supprimé : %s", s)
	}
	if code, _ := b.action(b.marie, "remettre"); code != 200 {
		t.Fatalf("événement : %d", code)
	}
	if apres := b.etat(tables...); apres != avant {
		t.Errorf("événement, différent après la remise :\n%s\n--- avant :\n%s", apres, avant)
	}

	// Contact et événement tous les deux jetés : le premier remis ne se lie
	// pas à un autre événement qui a pris le numéro.
	b.jeter(b.marie, "/contacts/4")
	b.sql(`DELETE FROM evenements WHERE id = 9`)
	b.sql(`INSERT INTO evenements (id, famille_id, titre, debut, fin, cree_le) VALUES (9, 1, 'Autre', 1800000000, 1800003600, 999)`)
	b.sql(`UPDATE vehicules SET garage_id = NULL, assureur_id = NULL`)
	b.sql(`INSERT INTO contacts (id, famille_id, nom, cree_le, modifie_le) VALUES (5, 1, 'Nouveau garage', 70, 70)`)
	b.sql(`UPDATE vehicules SET garage_id = 5`)
	if code, _ := b.action(b.marie, "remettre"); code != 200 {
		t.Fatal(code)
	}
	if s := b.un(`SELECT group_concat(evenement_id) FROM evenements_contacts`); s != "8" {
		t.Errorf("contact lié aux événements %s", s)
	}
	if s := b.un(`SELECT garage_id || ' ' || assureur_id FROM vehicules`); s != "5 4" {
		t.Errorf("garage et assureur : %s", s)
	}

	// Le conducteur a quitté la famille pendant ce temps.
	b.jeter(b.marie, "/agenda/8")
	b.sql(`UPDATE membres SET actif = 0 WHERE id = ?`, l)
	b.sql(`UPDATE corbeille SET contenu = replace(contenu, '"conducteur_id":' || ?, '"conducteur_id":' || ?)`, m, l)
	b.sql(`UPDATE corbeille SET contenu = replace(contenu, '"conducteur_id":"' || (SELECT cree_le FROM membres WHERE id = ?) || '"', '"conducteur_id":"' || (SELECT cree_le FROM membres WHERE id = ?) || '"')`, m, l)
	if code, _ := b.action(b.marie, "remettre"); code != 200 {
		t.Fatal(code)
	}
	if s := b.un(`SELECT conducteur_id FROM evenements WHERE id = 8`); s != "NULL" {
		t.Errorf("conducteur parti : %s", s)
	}
}

func TestCorbeilleNotesPrivees(t *testing.T) {
	b := nouveauBanc(t)
	m, l := b.parID["Marie"], b.parID["Léa"]
	b.sql(`INSERT INTO categories_notes (id, famille_id, nom, cree_le, parents) VALUES (2, 1, 'Cadeaux', 5, 1)`)
	b.sql(`INSERT INTO notes (id, famille_id, auteur_id, titre, texte, privee, cree_le, modifie_le, categorie_id) VALUES
		(1, 1, ?, 'Journal de Léa', 'x', 1, 1, 1, NULL), (2, 1, ?, '', 'Vélo pour Léa', 0, 2, 2, 2)`, l, m)
	b.sql(`INSERT INTO photos_notes (id, famille_id, note_id, fichier, taille, cree_le) VALUES (3, 1, 1, 'lea.jpg', 1, 1)`)
	photo := b.fichier("lea.jpg")

	// La note privée d'un enfant : lui seul la voit dans la corbeille.
	b.jeter(b.lea, "/notes/1")
	if _, p := b.lea.Get("/corbeille"); !strings.Contains(p, "Journal de Léa") {
		t.Fatal("note privée absente de la corbeille de son auteur")
	}
	if _, p := b.marie.Get("/corbeille"); strings.Contains(p, "Journal") {
		t.Fatal("note privée d'un enfant montrée à un parent")
	}
	le := b.un(`SELECT supprime_le FROM corbeille`)
	if code, _ := b.marie.Post("/corbeille/1/remettre", map[string]string{"le": le}); code != http.StatusNotFound {
		t.Fatalf("note privée d'un autre remise : %d", code)
	}
	if code, p := b.marie.Get("/famille/export.json"); code != 200 || !strings.Contains(p, `"corbeille":`) || strings.Contains(p, "Journal de Léa") {
		t.Fatal("note privée d'un autre dans l'export")
	}
	if code, p := b.action(b.lea, "remettre"); code != 200 || !strings.Contains(p, "Journal de Léa") {
		t.Fatalf("remise par l'enfant : %d", code)
	}

	// Une note cachée par sa catégorie le reste, même si la catégorie a disparu.
	b.jeter(b.marie, "/notes/2")
	if _, p := b.lea.Get("/corbeille"); strings.Contains(p, "Vélo") {
		t.Fatal("note des parents montrée à un enfant")
	}
	b.sql(`DELETE FROM categories_notes`)
	if code, _ := b.action(b.marie, "remettre"); code != 200 {
		t.Fatal(code)
	}
	if s := b.un(`SELECT parents || coalesce(categorie_id, '-') FROM notes WHERE id = 2`); s != "1-" {
		t.Errorf("note des parents remise : %s", s)
	}

	// Départ du membre : sa corbeille privée et ses fichiers partent.
	b.jeter(b.lea, "/notes/1")
	b.marie.Get("/famille")
	if code, _ := b.marie.Post(fmt.Sprintf("/famille/membres/%d/retirer", l), nil); code != 200 {
		t.Fatalf("départ : %d", code)
	}
	if b.un(`SELECT count(*) FROM corbeille`) != "0" || present(photo) {
		t.Error("corbeille privée gardée après le départ")
	}
}

func TestCorbeilleDuree(t *testing.T) {
	b := nouveauBanc(t)
	b.sql(`INSERT INTO notes (id, famille_id, titre, texte, cree_le, modifie_le) VALUES (1, 1, 'Vieille', 'x', 1, 1), (2, 1, 'Récente', 'x', 1, 1)`)
	b.sql(`INSERT INTO photos_notes (id, famille_id, note_id, fichier, taille, cree_le) VALUES (3, 1, 1, 'v.jpg', 1, 1), (4, 1, 2, 'r.jpg', 1, 1)`)
	v, rec := b.fichier("v.jpg"), b.fichier("r.jpg")
	b.jeter(b.marie, "/notes/1")
	b.jeter(b.marie, "/notes/2")
	if _, p := b.marie.Get("/corbeille"); !strings.Contains(p, "encore 30 jours") {
		t.Error("durée juste après la suppression")
	}
	b.sql(`UPDATE corbeille SET supprime_le = ? WHERE titre = 'Vieille'`, time.Now().Add(-(30*24+1)*time.Hour).Unix())
	b.sql(`UPDATE corbeille SET supprime_le = ? WHERE titre = 'Récente'`, time.Now().Add(-(29*24+1)*time.Hour).Unix())
	if _, p := b.marie.Get("/corbeille"); strings.Contains(p, "Vieille") || !strings.Contains(p, "dernier jour") {
		t.Error("page de la corbeille : durée")
	}
	b.a.Menage(context.Background())
	if b.un(`SELECT group_concat(titre) FROM corbeille`) != "Récente" || present(v) || !present(rec) {
		t.Error("ménage de la corbeille")
	}
	if code, _ := b.action(b.marie, "effacer"); code != 200 || present(rec) || b.un(`SELECT count(*) FROM corbeille`) != "0" {
		t.Error("effacer pour de bon")
	}
}

// Les documents d'un objet supprimé ne passent pas au suivant, à qui SQLite
// redonne le même numéro.
func TestDocumentsPasRecycles(t *testing.T) {
	b := nouveauBanc(t)
	b.sql(`UPDATE familles SET modules = ?`, tousModules+",voyages,activites,inventaire")
	for _, x := range []struct {
		module string
		champs map[string]string
	}{
		{"voyages", map[string]string{"nom": "Rome", "du": "2026-12-28", "au": "2026-12-30", "voyageur": "1"}},
		{"activites", map[string]string{"nom": "Judo"}},
		{"inventaire", map[string]string{"nom": "Montre", "piece": "Salon"}},
	} {
		creer := func() string {
			b.marie.Get("/" + x.module)
			b.marie.Post("/"+x.module, x.champs)
			return b.un(`SELECT max(id) FROM ` + x.module)
		}
		id := creer()
		if code, _ := b.marie.PostFichiers("/joints/"+x.module+"/"+id, nil, essai.Fichier{Champ: "fichier", Nom: "ancien-billet.pdf", Contenu: []byte("%PDF-1.4\n%%EOF")}); code != 200 {
			t.Fatalf("%s, document : %d", x.module, code)
		}
		if _, page := b.marie.Get("/" + x.module + "/" + id); !strings.Contains(page, "ancien-billet.pdf") {
			t.Fatalf("%s : document absent de sa fiche", x.module)
		}
		b.marie.Post("/"+x.module+"/"+id+"/supprimer", nil)
		if suivant := creer(); suivant != id {
			t.Fatalf("%s : numéro %s pas repris (%s)", x.module, id, suivant)
		}
		if _, page := b.marie.Get("/" + x.module + "/" + id); strings.Contains(page, "ancien-billet.pdf") {
			t.Errorf("%s : le nouveau montre le document de l'ancien", x.module)
		}
		b.a.EffacerJointsOrphelins(context.Background())
		if n := b.un(`SELECT count(*) FROM pieces_jointes`); n != "0" {
			t.Errorf("%s : %s document(s) après le ménage", x.module, n)
		}
	}
}

// Un événement jeté, puis la famille change de fuseau : il revient à sa date.
func TestCorbeilleChangementDeFuseau(t *testing.T) {
	b := nouveauBanc(t)
	paris, _ := time.LoadLocation("Europe/Paris")
	ici, err := time.LoadLocation("America/Martinique")
	if err != nil {
		t.Fatal(err)
	}
	jour := time.Date(2027, 1, 4, 0, 0, 0, 0, paris)
	creer := func() {
		// 1 : journée entière ; 2 : chaque mardi à 1 h, sauf le 12 janvier.
		b.sql(`INSERT INTO evenements (id, famille_id, titre, debut, fin, journee, cree_le) VALUES (1, 1, 'Vacances', ?, ?, 1, 1)`, jour.Unix(), jour.AddDate(0, 0, 1).Unix()-1)
		mardi := jour.AddDate(0, 0, 1).Add(time.Hour)
		b.sql(`INSERT INTO evenements (id, famille_id, titre, debut, fin, repetition, cree_le) VALUES (2, 1, 'Garde de nuit', ?, ?, 'semaine', 1)`, mardi.Unix(), mardi.Add(time.Hour).Unix())
		b.sql(`INSERT INTO evenements_exceptions (evenement_id, jour) VALUES (2, '2027-01-12')`)
	}
	fuseau := func(f string) {
		b.marie.Get("/famille")
		if code, _ := b.marie.Post("/famille/reglages", map[string]string{"nom": "Martin", "fuseau": f, "devise": "EUR"}); code != 200 {
			t.Fatalf("réglages : %d", code)
		}
	}
	date := func() string {
		var d int64
		if err := b.a.DB.QueryRow(`SELECT debut FROM evenements WHERE id = 1`).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return time.Unix(d, 0).In(ici).Format("2006-01-02 15:04")
	}
	creer()
	b.jeter(b.marie, "/agenda/1")
	b.jeter(b.marie, "/agenda/2")
	fuseau("America/Martinique")
	b.action(b.marie, "remettre")
	b.action(b.marie, "remettre")
	if d := date(); d != "2027-01-04 00:00" {
		t.Errorf("journée du 4 janvier remise le %s", d)
	}
	if j := b.un(`SELECT jour FROM evenements_exceptions WHERE evenement_id = 2`); j != "2027-01-11" {
		t.Errorf("fois annulée le %s, attendu le 11", j)
	}

	// Jeté par une version d'avant (fuseau pas noté) : remis tel quel.
	b.sql(`DELETE FROM evenements`)
	fuseau("Europe/Paris")
	creer()
	b.jeter(b.marie, "/agenda/1")
	b.sql(`UPDATE corbeille SET contenu = json_remove(contenu, '$.fuseau')`)
	fuseau("America/Martinique")
	b.action(b.marie, "remettre")
	if d := date(); d != "2027-01-03 19:00" {
		t.Errorf("ancien élément remis le %s", d)
	}
}
