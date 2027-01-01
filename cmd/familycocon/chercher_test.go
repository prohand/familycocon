// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// Recherche globale : trouve dans plusieurs modules, sans accents ; un
// enfant ne voit ni le budget ni les notes privées des autres.
func TestRechercheGlobale(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	paris, _ := time.LoadLocation("Europe/Paris")
	auj := time.Now().In(paris).Format("2006-01-02")
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Dentiste Hélène", "date": auj})
	if code, p := marie.Post("/notes", map[string]string{"titre": "Numéro d'Hélène", "texte": "06…"}); code != 200 {
		t.Fatalf("note : %d %s", code, p)
	}
	marie.Post("/notes", map[string]string{"titre": "Cadeau Hélène", "texte": "secret", "visibilite": "privee"})
	marie.Post("/budget", map[string]string{"montant": "40", "categorie": "sante", "libelle": "Hélène dentiste", "jour": auj})

	_, page := marie.Get("/chercher?q=" + url.QueryEscape("helene"))
	for _, attendu := range []string{"Dentiste Hélène", "Numéro d&#39;Hélène", "Cadeau Hélène", "Hélène dentiste"} {
		if !strings.Contains(page, attendu) {
			t.Fatalf("%q absent de la recherche :\n%s", attendu, page)
		}
	}
	_, page = lea.Get("/chercher?q=" + url.QueryEscape("HÉLÈNE"))
	if !strings.Contains(page, "Dentiste Hélène") || strings.Contains(page, "Cadeau Hélène") || strings.Contains(page, "Hélène dentiste") {
		t.Fatalf("recherche d'un enfant :\n%s", page)
	}
	// Une lettre : rien n'est cherché.
	if _, page = marie.Get("/chercher?q=h"); strings.Contains(page, "Dentiste") {
		t.Fatal("recherche d'une seule lettre")
	}
}

// Export de la famille : JSON valide, toutes les sections, aucun secret,
// pas les notes privées des autres ; réservé aux parents.
func TestExportFamille(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	lea.Get("/notes/nouvelle")
	lea.Post("/notes", map[string]string{"titre": "Journal de Léa", "texte": "secret", "visibilite": "privee"})
	marie.Get("/courses")
	marie.Post("/notes", map[string]string{"titre": "Code wifi", "texte": "nid"})
	if code, _ := lea.Get("/famille/export.json"); code != 403 {
		t.Fatalf("export ouvert à un enfant : %d", code)
	}
	code, corps := marie.Get("/famille/export.json")
	if code != 200 {
		t.Fatalf("export : %d", code)
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal([]byte(corps), &d); err != nil {
		t.Fatalf("JSON invalide : %v\n%s", err, corps)
	}
	for _, sec := range []string{"famille", "membres", "courses_listes", "agenda_evenements", "budget_operations", "notes", "projets_etapes"} {
		if _, ok := d[sec]; !ok {
			t.Errorf("section %q absente", sec)
		}
	}
	for _, interdit := range []string{"argon2", "Mdp", "Pin", "Totp", "Journal de Léa"} {
		if strings.Contains(corps, interdit) {
			t.Errorf("%q dans l'export", interdit)
		}
	}
	if !strings.Contains(corps, "Code wifi") {
		t.Error("note partagée absente")
	}
}

// Fiche contact : « Cité par » (vétérinaire d'un animal).
func TestContactCitePar(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	marie.Get("/contacts/nouveau")
	_, page := marie.Post("/contacts", map[string]string{"nom": "Dr Martin", "metier": "Vétérinaire"})
	id := essai.Trouver(t, page, `action="/contacts/(\d+)/favori"`)
	marie.Post("/animaux", map[string]string{"nom": "Rex", "espece": "chien", "veterinaire_id": id})
	if _, page = marie.Get("/contacts/" + id); !strings.Contains(page, "Cité par") || !strings.Contains(page, "Rex · vétérinaire") {
		t.Fatalf("« Cité par » absent :\n%s", page)
	}
}

// Chaque table de la base est dans l'export, ou écartée pour une raison
// écrite ici. Une nouvelle table fait échouer ce test : à décider.
func TestExportToutesLesTables(t *testing.T) {
	b := nouveauBanc(t)
	b.sql(`INSERT INTO garanties (id, famille_id, nom, cree_le) VALUES (1, 1, 'Lave-linge', 1)`)
	// Photos : pas celles d'une note privée ni d'un projet privé d'un autre.
	b.sql(`INSERT INTO notes (id, famille_id, titre, texte, privee, auteur_id, cree_le, modifie_le) VALUES (1, 1, 'A', '', 0, ?1, 1, 1), (2, 1, 'B', '', 1, ?1, 1, 1)`, b.parID["Léa"])
	b.sql(`INSERT INTO photos_notes (id, famille_id, note_id, fichier, taille, cree_le) VALUES (1, 1, 1, 'f1.jpg', 501, 1), (2, 1, 2, 'f2.jpg', 502, 1)`)
	b.sql(`INSERT INTO projets (id, famille_id, nom, perso_de, cree_le) VALUES (1, 1, 'Secret', ?, 1)`, b.parID["Léa"])
	b.sql(`INSERT INTO carnet (id, famille_id, module, objet_id, jour, libelle, cree_le) VALUES (1, 1, 'projets', 1, '2026-12-01', 'x', 1), (2, 1, 'vehicules', 1, '2026-12-01', 'y', 1)`)
	b.sql(`INSERT INTO pieces (id, famille_id, carnet_id, fichier, taille, cree_le) VALUES (1, 1, 1, 'f3.jpg', 503, 1), (2, 1, 2, 'f4.jpg', 504, 1)`)
	code, corps := b.marie.Get("/famille/export.json")
	var d map[string]json.RawMessage
	if err := json.Unmarshal([]byte(corps), &d); code != 200 || err != nil {
		t.Fatalf("export : %d %v", code, err)
	}
	if !strings.Contains(string(d["garanties"]), "Lave-linge") {
		t.Errorf("garantie absente : %s", d["garanties"])
	}
	for _, x := range []struct{ section, la, pasLa string }{{"photos_notes", "501", "502"}, {"photos_carnet", "504", "503"}} {
		if v := string(d[x.section]); !strings.Contains(v, x.la) || strings.Contains(v, x.pasLa) {
			t.Errorf("%s : %s", x.section, v)
		}
	}

	// Table → section, quand le nom n'est pas le même.
	autreNom := map[string]string{
		"listes": "courses_listes", "produits": "courses_produits", "produits_connus": "courses_produits_connus",
		"categories_taches": "taches_categories", "taches_etapes": "taches_sous_taches", "categories_notes": "notes_categories",
		"evenements": "agenda_evenements", "evenements_membres": "agenda_participants", "evenements_contacts": "agenda_contacts",
		"evenements_exceptions": "agenda_fois", "evenements_conducteurs": "agenda_conducteurs",
		"repas": "menus_repas", "recettes": "menus_recettes",
		"operations": "budget_operations", "recurrences": "budget_recurrences",
		"missions": "enfants_missions", "missions_faites": "enfants_missions_faites", "recompenses": "enfants_recompenses",
		"echanges": "enfants_echanges", "etoiles_bonus": "enfants_etoiles_bonus", "poche": "enfants_poche", "poche_regles": "enfants_poche_regles",
		"cartes": "cartes_fidelite", "pieces": "photos_carnet", "voyages_resas": "voyages_reservations",
		"projet_etapes": "projets_etapes", "projet_versements": "projets_versements", "familles": "famille",
		"habitudes_avant": "habitudes_anciennes_regles",
	}
	ecartees := map[string]string{
		"abonnements_push": "secret (adresse d'un appareil)", "agenda_ical": "secret (lien de l'agenda)", "appareils": "secret",
		"codes_secours": "secret", "invitations": "secret (lien)", "passkeys": "secret", "sessions": "secret",
		"soirees":            "lien secret d'un soir, effacé ensuite",
		"serveur":            "réglages du serveur, pas de la famille",
		"schema_version":     "version de la base",
		"journal":            "nouvelles des 7 derniers jours (SPEC)",
		"modules_usage":      "dernier jour d'ouverture de chaque module",
		"evenements_rappels": "rappels déjà envoyés", "taches_rappels": "rappels déjà envoyés",
		"ecole_sacs": "coches du sac, effacées après quelques jours", "poubelles_sorties": "coches des bacs, effacées après quelques jours",
		"corbeille_fichiers": "fichiers cités par la corbeille", "fuelio_lignes": "repères de la reprise Fuelio",
		"reprises": "repères de la reprise Tududi",
	}
	rows, err := b.a.DB.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatal(err)
		}
		section := table
		if s := autreNom[table]; s != "" {
			section = s
		}
		_, exportee := d[section]
		if _, ecartee := ecartees[table]; exportee == ecartee {
			t.Errorf("table %q : dans l'export %v, écartée %v", table, exportee, ecartee)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
