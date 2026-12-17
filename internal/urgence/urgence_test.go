// SPDX-License-Identifier: GPL-3.0-or-later

package urgence

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/config"
	"familycocon/internal/essai"
)

// Fiche urgence : lisible par tous les membres (pas sans session),
// modifiable par un parent seulement ; plafonds de taille ; la santé d'un
// enfant parti est effacée.
func TestFicheUrgenceDroits(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	leo := essai.Enfant(t, srv, marie, "Léo")
	_, fam := marie.Get("/famille")
	idLeo := essai.Trouver(t, fam, `/famille/membres/(\d+)/pin`)

	// Sans session : vers la connexion.
	if _, page := essai.NouveauNavigateur(t, srv).Get("/urgence"); !strings.Contains(page, "Connexion") && !strings.Contains(page, "connexion") {
		t.Fatal("fiche lisible sans session")
	}
	// Fiche vide : les numéros nationaux sont là.
	code, page := leo.Get("/urgence")
	if code != 200 || !strings.Contains(page, `href="tel:15"`) || !strings.Contains(page, `href="tel:112"`) || !strings.Contains(page, "Centre antipoison") {
		t.Fatalf("fiche vide : %d", code)
	}
	if strings.Contains(page, "/urgence/modifier") {
		t.Fatal("lien « Modifier » montré à un enfant")
	}
	// Un enfant ne modifie pas.
	if code, _ := leo.Get("/urgence/modifier"); code != http.StatusForbidden {
		t.Fatalf("formulaire ouvert à un enfant : %d", code)
	}
	if code, _ := leo.Post("/urgence", map[string]string{"consignes": "Pas de coucher !"}); code != http.StatusForbidden {
		t.Fatalf("enfant : %d", code)
	}

	// Un parent remplit la fiche.
	_, form := marie.Get("/urgence/modifier")
	if !strings.Contains(form, `name="sante_`+idLeo+`"`) || strings.Contains(form, `name="sante_1"`) {
		t.Fatal("santé : un champ par enfant (pas pour les parents)")
	}
	champs := map[string]string{"adresse": "3 rue des Lilas\n75000 Paris", "joindre": "Maman : 06 11 22 33 44",
		"medecin": "Dr Durand", "medecin_tel": "01 02 03 04 05", "ecole": "École Jules-Ferry", "ecole_tel": "+33 1 44 55 66 77",
		"antipoison": "01 40 05 48 48", "consignes": "Coucher à 20 h 30 <script>alert(1)</script>",
		"sante_" + idLeo: "Allergie aux arachides", "sante_1": "pas pour un parent"}
	if code, _ := marie.Post("/urgence", champs); code != 200 {
		t.Fatalf("enregistrement : %d", code)
	}
	_, page = leo.Get("/urgence")
	for _, attendu := range []string{"3 rue des Lilas", "Dr Durand", `href="tel:0102030405"`, `href="tel:&#43;33144556677"`,
		`href="tel:0140054848"`, "Allergie aux arachides", "&lt;script&gt;", "Mise à jour le " + strings.ToLower(appli.JourFR(essai.Maintenant())), "par Marie"} {
		if !strings.Contains(page, attendu) {
			t.Fatalf("%q absent de la fiche", attendu)
		}
	}
	if strings.Contains(page, "pas pour un parent") {
		t.Fatal("santé d'un parent enregistrée")
	}

	// Plafonds et numéros.
	marie.Get("/urgence/modifier")
	for nom, valeur := range map[string]string{
		"consignes": strings.Repeat("a", consignesMax+1), "adresse": strings.Repeat("a", adresseMax+1),
		"medecin_tel": "appelle-moi", "antipoison": strings.Repeat("1", telMax+1), "sante_" + idLeo: strings.Repeat("é", santeMax+1),
	} {
		if code, _ := marie.Post("/urgence", map[string]string{nom: valeur}); code != http.StatusBadRequest {
			t.Fatalf("%s trop long ou invalide accepté : %d", nom, code)
		}
	}
	if _, page = leo.Get("/urgence"); !strings.Contains(page, "Dr Durand") {
		t.Fatal("fiche changée par un envoi refusé")
	}

	// Santé vidée : la ligne part.
	champs["sante_"+idLeo] = ""
	marie.Post("/urgence", champs)
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM urgence_sante").Scan(&n); err != nil || n != 0 {
		t.Fatalf("santé vide gardée : %d %v", n, err)
	}
	// Léo quitte la famille : sa santé est effacée.
	champs["sante_"+idLeo] = "Asthme"
	marie.Post("/urgence", champs)
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/membres/"+idLeo+"/retirer", nil); code != 200 {
		t.Fatalf("retrait de Léo : %d", code)
	}
	if err := a.DB.QueryRow("SELECT count(*) FROM urgence_sante").Scan(&n); err != nil || n != 0 {
		t.Fatalf("santé d'un enfant parti gardée : %d %v", n, err)
	}
}

// Une famille ne lit pas la fiche d'une autre.
func TestFicheUrgenceAutreFamille(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		a.Config.Inscriptions = config.InscriptionOuverte // deux familles
		Brancher(a)
	})
	marie := essai.Famille(t, srv)
	marie.Get("/urgence/modifier")
	marie.Post("/urgence", map[string]string{"consignes": "Secret des Martin"})
	autre := essai.NouveauNavigateur(t, srv)
	if code, _ := autre.Post("/inscription", map[string]string{"famille": "Famille Durand", "prenom": "Jean", "identifiant": "jean",
		"mdp": "un grand nid douillet", "mdp2": "un grand nid douillet"}); code != 200 {
		t.Fatalf("inscription de la seconde famille : %d", code)
	}
	if _, page := autre.Get("/urgence"); strings.Contains(page, "Secret des Martin") || !strings.Contains(page, "Famille Durand") {
		t.Fatal("fiche d'une autre famille lue")
	}
}

// Deux enregistrements croisés : le second (formulaire ouvert avant le
// premier) est refusé ; un enfant absent du formulaire garde sa santé.
func TestFicheUrgenceVersion(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	_, form := marie.Get("/urgence/modifier")
	v0 := essai.Trouver(t, form, `name="version" value="(\d+)"`)
	if code, _ := marie.Post("/urgence", map[string]string{"consignes": "Premier", "version": v0}); code != 200 {
		t.Fatalf("premier enregistrement : %d", code)
	}
	// Formulaire ouvert avant le premier enregistrement : refusé.
	if code, _ := marie.Post("/urgence", map[string]string{"consignes": "Écrasé", "version": v0}); code != http.StatusConflict {
		t.Fatalf("enregistrement croisé accepté : %d", code)
	}
	if _, page := marie.Get("/urgence"); !strings.Contains(page, "Premier") || strings.Contains(page, "Écrasé") {
		t.Fatal("fiche écrasée")
	}
	// Formulaire ouvert, puis Léo arrive et sa santé est notée.
	_, form = marie.Get("/urgence/modifier")
	v1 := essai.Trouver(t, form, `name="version" value="(\d+)"`)
	essai.Enfant(t, srv, marie, "Léo")
	_, fam := marie.Get("/famille")
	idLeo := essai.Trouver(t, fam, `/famille/membres/(\d+)/pin`)
	if _, err := a.DB.Exec(`INSERT INTO urgence_sante (membre_id, famille_id, sante) SELECT id, famille_id, 'Asthme' FROM membres WHERE id = ?`, idLeo); err != nil {
		t.Fatal(err)
	}
	// L'ancien formulaire (sans champ pour Léo) n'efface pas sa santé.
	if code, _ := marie.Post("/urgence", map[string]string{"consignes": "Deuxième", "version": v1}); code != 200 {
		t.Fatalf("deuxième enregistrement : %d", code)
	}
	var n int
	if err := a.DB.QueryRow(`SELECT count(*) FROM urgence_sante WHERE sante = 'Asthme'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("santé d'un enfant absent du formulaire effacée : %d %v", n, err)
	}
}
