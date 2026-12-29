// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Pièces jointes d'une note : envoi, droits, type vérifié, téléchargement,
// suppression, ménage quand la note disparaît.
func TestJointsNotes(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/notes", map[string]string{"titre": "Assurance", "texte": "contrat"})
	marie.Post("/notes", map[string]string{"titre": "Secret", "texte": "x", "visibilite": "privee"})
	_, p := marie.Get("/notes")
	assurance := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Assurance</h3>`)
	secret := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Secret</h3>`)

	pdf := []byte("%PDF-1.4\n% contrat\n" + strings.Repeat("x", 3000))
	_, p = marie.Get("/notes/" + assurance)
	if !strings.Contains(p, `action="/joints/notes/`+assurance+`"`) {
		t.Fatalf("bouton « Joindre un fichier » absent :\n%s", p)
	}
	code, _ := marie.PostFichiers("/joints/notes/"+assurance, map[string]string{"retour": "/notes/" + assurance},
		essai.Fichier{Champ: "fichier", Nom: "Contrat 2026.pdf", Contenu: pdf},
		essai.Fichier{Champ: "fichier", Nom: "liste.csv", Contenu: []byte("nom;prix\npain;1\n")})
	if code != http.StatusOK {
		t.Fatalf("envoi : %d", code)
	}
	_, p = marie.Get("/notes/" + assurance)
	id := essai.Trouver(t, p, `href="/joints/(\d+)/voir\?retour=[^"]*">📄 <span class="nom-joint">Contrat 2026.pdf`)
	if !strings.Contains(p, "liste.csv") || !strings.Contains(p, "📄") {
		t.Fatalf("pièces non montrées :\n%s", p)
	}
	// Demandé par htmx : jamais mis dans la page, le navigateur va le chercher.
	marie.Htmx = true
	if _, corps := marie.Get("/joints/" + id + "/Contrat%202026.pdf?telecharger=1"); corps != "" || marie.EnTetes.Get("HX-Redirect") != "/joints/"+id+"/Contrat%202026.pdf?telecharger=1" {
		t.Errorf("fichier donné à htmx : %d octets, %q", len(corps), marie.EnTetes.Get("HX-Redirect"))
	}
	marie.Htmx = false
	if _, p = marie.Get("/notes"); !strings.Contains(p, "📎 2") {
		t.Fatal("nombre de pièces absent de la carte")
	}
	// Refusés : une page web déguisée, un programme, un faux PDF.
	for _, f := range []essai.Fichier{
		{Champ: "fichier", Nom: "piege.html", Contenu: []byte("<script>alert(1)</script>")},
		{Champ: "fichier", Nom: "jeu.exe", Contenu: []byte("MZ\x90\x00")},
		{Champ: "fichier", Nom: "faux.pdf", Contenu: []byte("<html><script>x</script>")},
		{Champ: "fichier", Nom: "page.txt", Contenu: []byte("<!DOCTYPE html><html><script>x</script></html>")},
	} {
		if code, _ := marie.PostFichiers("/joints/notes/"+assurance, nil, f); code != http.StatusBadRequest {
			t.Errorf("%s accepté : %d", f.Nom, code)
		}
	}
	// Gros envoi de fichiers sans l'en-tête X-Jeton (jeton seulement dans
	// le formulaire) : refusé sans lire le corps (il serait gardé en mémoire).
	jeton := marie.Jeton
	marie.Jeton = ""
	code, _ = marie.PostFichiers("/joints/notes/"+assurance, map[string]string{"_jeton": jeton},
		essai.Fichier{Champ: "fichier", Nom: "b.pdf", Contenu: append(bytes.Clone(pdf), bytes.Repeat([]byte("x"), 9<<20)...)})
	marie.Jeton = jeton
	if code != http.StatusForbidden {
		t.Fatalf("envoi multipart sans en-tête X-Jeton : %d", code)
	}
	// Trop gros (10 Mo au plus).
	gros := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 10<<20)...)
	if code, _ := marie.PostFichiers("/joints/notes/"+assurance, nil, essai.Fichier{Champ: "fichier", Nom: "gros.pdf", Contenu: gros}); code != http.StatusRequestEntityTooLarge {
		t.Errorf("fichier de plus de 10 Mo accepté : %d", code)
	}

	// Téléchargement : PDF ouvert dans le navigateur, type choisi par le serveur.
	rep, err := marie.C.Get(srv.URL + "/joints/" + id + "/x")
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != 200 || rep.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rep.Header.Get("Content-Disposition"), "inline") ||
		rep.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("téléchargement : %d %v", rep.StatusCode, rep.Header)
	}
	// Léa voit la note partagée (elle télécharge), mais ne peut ni ajouter ni retirer.
	if code, _ := lea.Get("/joints/" + id + "/x"); code != 200 {
		t.Fatalf("Léa ne télécharge pas : %d", code)
	}
	if code, _ := lea.PostFichiers("/joints/notes/"+assurance, nil, essai.Fichier{Champ: "fichier", Nom: "a.pdf", Contenu: pdf}); code != http.StatusForbidden {
		t.Fatalf("Léa ajoute une pièce : %d", code)
	}
	if code, _ := lea.Post("/joints/"+id+"/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("Léa retire une pièce : %d", code)
	}
	// Note privée de Marie : Léa ne voit pas ses pièces.
	marie.PostFichiers("/joints/notes/"+secret, nil, essai.Fichier{Champ: "fichier", Nom: "journal.pdf", Contenu: pdf})
	_, p = marie.Get("/notes/" + secret)
	idSecret := essai.Trouver(t, p, `href="/joints/(\d+)/voir\?retour=[^"]*">📄 <span class="nom-joint">journal.pdf`)
	if code, _ := lea.Get("/joints/" + idSecret + "/x"); code != http.StatusNotFound {
		t.Fatalf("pièce d'une note privée téléchargée par Léa : %d", code)
	}
	// Un module inconnu : refusé.
	if code, _ := marie.PostFichiers("/joints/inconnu/1", nil, essai.Fichier{Champ: "fichier", Nom: "a.pdf", Contenu: pdf}); code != http.StatusForbidden {
		t.Fatalf("module inconnu : %d", code)
	}
	// Retirée par Marie.
	if code, _ := marie.Post("/joints/"+id+"/supprimer", map[string]string{"retour": "/notes/" + assurance}); code != 200 {
		t.Fatalf("retrait : %d", code)
	}
	if code, _ := marie.Get("/joints/" + id + "/x"); code != http.StatusNotFound {
		t.Fatal("pièce retirée encore là")
	}
	// Note supprimée : ses pièces partent au ménage.
	marie.Post("/notes/"+secret+"/supprimer", nil)
	// Léa crée aussitôt une note : SQLite lui redonne l'id de la note
	// supprimée (la dernière), mais pas sa pièce jointe.
	lea.Post("/notes", map[string]string{"titre": "Ma note", "texte": "coucou"})
	_, p = lea.Get("/notes")
	if essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Ma note</h3>`) != secret {
		t.Fatal("essai à revoir : l'id de la note supprimée n'est pas redonné")
	}
	if code, _ := lea.Get("/joints/" + idSecret + "/x"); code != http.StatusNotFound {
		t.Fatalf("pièce de la note privée supprimée reprise par la note de Léa : %d", code)
	}
	if _, p = lea.Get("/notes/" + secret); strings.Contains(p, "journal.pdf") {
		t.Fatal("pièce de la note privée supprimée montrée sur la note de Léa")
	}
	a.EffacerJointsOrphelins(context.Background())
	if code, _ := marie.Get("/joints/" + idSecret + "/x"); code != http.StatusNotFound {
		t.Fatal("pièce d'une note supprimée encore là")
	}
}

// Pièces jointes choisies dès la création d'une note : gardées une fois la
// note créée ; un fichier refusé n'empêche pas la note ; le bouton cliqué
// (que htmx met après les fichiers) est bien lu.
func TestJointsCreationNote(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)

	// Le formulaire de création propose les fichiers.
	if _, p := marie.Get("/notes/nouvelle"); !strings.Contains(p, `enctype="multipart/form-data"`) || !strings.Contains(p, "data-joints-creation") {
		t.Fatalf("champ « Pièces jointes » absent de la création :\n%s", p)
	}
	// Une note et deux fichiers (plus de 1 Mio en tout : taille d'envoi des
	// pièces jointes, pas celle d'un formulaire).
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 2<<20)...)
	code, p := marie.PostFichiers("/notes", map[string]string{"titre": "Garantie", "texte": "frigo", "couleur": "2"},
		essai.Fichier{Champ: "fichier", Nom: "facture.pdf", Contenu: pdf},
		essai.Fichier{Champ: "fichier", Nom: "liste.csv", Contenu: []byte("a;b\n1;2\n")})
	if code != http.StatusOK || !strings.Contains(p, "Note enregistrée ✓ · 2 pièces jointes 📎") {
		t.Fatalf("création avec fichiers : %d\n%s", code, p)
	}
	_, p = marie.Get("/notes")
	id := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Garantie</h3>`)
	if _, p = marie.Get("/notes/" + id); !strings.Contains(p, "facture.pdf") || !strings.Contains(p, "liste.csv") || !strings.Contains(p, "frigo") {
		t.Fatalf("pièces ou texte absents :\n%s", p)
	}

	// Un fichier refusé : la note est créée quand même, et on le dit.
	code, p = marie.PostFichiers("/notes", map[string]string{"titre": "Piège", "texte": "x"},
		essai.Fichier{Champ: "fichier", Nom: "page.html", Contenu: []byte("<script>x</script>")})
	if code != http.StatusOK || !strings.Contains(p, "⚠️ Fichier refusé") {
		t.Fatalf("fichier refusé à la création : %d\n%s", code, p)
	}
	if _, p = marie.Get("/notes"); !strings.Contains(p, "<h3>Piège</h3>") {
		t.Fatal("note non créée après un fichier refusé")
	}

	// Comme htmx : aucun fichier choisi (champ vide), puis le bouton cliqué
	// « Enregistrer et ajouter des photos » après les fichiers.
	var corps bytes.Buffer
	mw := multipart.NewWriter(&corps)
	_ = mw.WriteField("titre", "Sans fichier")
	_ = mw.WriteField("texte", "rien")
	w, _ := mw.CreateFormFile("fichier", "")
	_, _ = w.Write(nil)
	_ = mw.WriteField("suite", "ouvrir")
	_ = mw.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/notes", &corps)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Jeton", marie.Jeton)
	req.Header.Set("HX-Request", "true")
	rep, err := marie.C.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusNoContent || !strings.HasSuffix(rep.Header.Get("HX-Location"), "?modifier=1") {
		t.Fatalf("bouton après les fichiers non lu : %d %q", rep.StatusCode, rep.Header.Get("HX-Location"))
	}

	// Une note vide : refusée, sans rien garder.
	if code, _ := marie.PostFichiers("/notes", map[string]string{"titre": ""},
		essai.Fichier{Champ: "fichier", Nom: "a.pdf", Contenu: pdf}); code != http.StatusBadRequest {
		t.Fatalf("note vide avec fichier : %d", code)
	}
	// Sans JavaScript (jeton dans le formulaire, petit envoi) : gardé aussi.
	jeton := marie.Jeton
	marie.Jeton = ""
	code, p = marie.PostFichiers("/notes", map[string]string{"_jeton": jeton, "titre": "Sans script"},
		essai.Fichier{Champ: "fichier", Nom: "devis.pdf", Contenu: pdf})
	if code != http.StatusOK || !strings.Contains(p, "1 pièce jointe 📎") {
		t.Fatalf("création sans JavaScript : %d\n%s", code, p)
	}
	// Gros envoi sans l'en-tête X-Jeton : refusé sans lire le corps (la
	// page reçue a remis le jeton : on l'enlève encore).
	marie.Jeton = ""
	code, _ = marie.PostFichiers("/notes", map[string]string{"_jeton": jeton, "titre": "x"},
		essai.Fichier{Champ: "fichier", Nom: "b.pdf", Contenu: append(bytes.Clone(pdf), bytes.Repeat([]byte("x"), 7<<20)...)})
	marie.Jeton = jeton
	if code != http.StatusForbidden {
		t.Fatalf("création multipart sans en-tête X-Jeton : %d", code)
	}
}

// Visionneuse : PDF, image et courriel s'ouvrent dans une page de l'appli
// (avec « ✕ Fermer ») ; le reste est téléchargé. Courriels .eml acceptés
// (pas une page web renommée), montrés en texte seulement.
func TestVisionneuse(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/notes", map[string]string{"titre": "Maison", "texte": "x", "visibilite": "privee"})
	_, p := marie.Get("/notes")
	note := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Maison</h3>`)
	eml := "From: Banque <b@exemple.fr>\r\nSubject: =?UTF-8?Q?Relev=C3=A9?=\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
		"<p>Votre relevé</p><script>alert(1)</script>\r\n"
	code, _ := marie.PostFichiers("/joints/notes/"+note, nil,
		essai.Fichier{Champ: "fichier", Nom: "plan.pdf", Contenu: []byte("%PDF-1.4\nplan")},
		essai.Fichier{Champ: "fichier", Nom: "releve.eml", Contenu: []byte(eml)},
		essai.Fichier{Champ: "fichier", Nom: "liste.csv", Contenu: []byte("a;b\n")})
	if code != http.StatusOK {
		t.Fatalf("envoi : %d", code)
	}
	// Un faux courriel (page web renommée) : refusé.
	if code, _ := marie.PostFichiers("/joints/notes/"+note, nil,
		essai.Fichier{Champ: "fichier", Nom: "piege.eml", Contenu: []byte("<html><script>x</script></html>")}); code != http.StatusBadRequest {
		t.Fatalf("faux .eml accepté : %d", code)
	}
	_, p = marie.Get("/notes/" + note)
	pdf := essai.Trouver(t, p, `href="/joints/(\d+)/voir\?retour=%2Fnotes%2F`+note+`">📄`)
	courriel := essai.Trouver(t, p, `href="/joints/(\d+)/voir\?retour=[^"]*">✉️`)
	if !strings.Contains(p, `/liste.csv?telecharger=1" download hx-boost="false">`) {
		t.Fatalf("le CSV n'est pas téléchargé directement :\n%s", p)
	}

	// PDF : la page de l'appli, « ✕ Fermer » ramène à la note.
	_, v := marie.Get("/joints/" + pdf + "/voir?retour=/notes/" + note)
	if !strings.Contains(v, `data-pdf="/joints/`+pdf+`/plan.pdf"`) || !strings.Contains(v, `href="/notes/`+note+`">✕ Fermer`) ||
		!strings.Contains(v, `/plan.pdf?telecharger=1" download`) {
		t.Fatalf("visionneuse PDF :\n%s", v)
	}
	// Retour vers un autre site : refusé (accueil).
	if _, v = marie.Get("/joints/" + pdf + "/voir?retour=//autre.site"); !strings.Contains(v, `href="/">✕ Fermer`) {
		t.Fatal("retour vers un autre site accepté")
	}
	// « Télécharger » : toujours en pièce jointe.
	rep, err := marie.C.Get(srv.URL + "/joints/" + pdf + "/plan.pdf?telecharger=1")
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if !strings.HasPrefix(rep.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("téléchargement : %v", rep.Header)
	}
	// Courriel : en-têtes et texte, jamais le HTML du message.
	_, v = marie.Get("/joints/" + courriel + "/voir")
	if !strings.Contains(v, "Relevé") || !strings.Contains(v, "Votre relevé") || !strings.Contains(v, "Banque &lt;b@exemple.fr&gt;") ||
		strings.Contains(v, "alert(1)") || strings.Contains(v, "<p>Votre") {
		t.Fatalf("visionneuse courriel :\n%s", v)
	}
	// Téléchargé tel quel, jamais ouvert par le navigateur.
	rep, err = marie.C.Get(srv.URL + "/joints/" + courriel + "/x")
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.Header.Get("Content-Type") != "message/rfc822" || !strings.HasPrefix(rep.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("courriel téléchargé : %v", rep.Header)
	}
	// Note privée : Léa ne voit pas la visionneuse.
	if code, _ := lea.Get("/joints/" + pdf + "/voir"); code != http.StatusNotFound {
		t.Fatalf("visionneuse d'une note privée ouverte par Léa : %d", code)
	}
	// PDF.js servi compressé, comme module JavaScript.
	req, _ := http.NewRequest("GET", srv.URL+"/ocr/pdfjs65/pdf.min.mjs", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rep, err = http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != 200 || !strings.HasPrefix(rep.Header.Get("Content-Type"), "text/javascript") || rep.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("PDF.js : %d %v", rep.StatusCode, rep.Header)
	}
}

// Images d'un courriel : montrées dans la visionneuse (lues dans le
// message) ; un autre fichier joint au message est toujours téléchargé,
// jamais ouvert (une page web jointe ne s'exécute pas).
func TestCourrielImages(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/notes", map[string]string{"titre": "Photos", "texte": "x"})
	_, p := marie.Get("/notes")
	note := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Photos</h3>`)
	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 40, 30)))
	eml := "From: a@b.fr\r\nSubject: Photos\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nRegarde !\r\n" +
		"--b\r\nContent-Type: image/png; name=\"chat.png\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(img.Bytes()) + "\r\n" +
		"--b\r\nContent-Type: text/html; name=\"piege.html\"\r\nContent-Disposition: attachment; filename=\"piege.html\"\r\n\r\n<script>alert(1)</script>\r\n" +
		"--b\r\nContent-Type: image/png; name=\"faux.png\"\r\n\r\n<script>alert(2)</script>\r\n" +
		"--b--\r\n"
	if code, _ := marie.PostFichiers("/joints/notes/"+note, nil, essai.Fichier{Champ: "fichier", Nom: "photos.eml", Contenu: []byte(eml)}); code != 200 {
		t.Fatalf("envoi : %d", code)
	}
	_, p = marie.Get("/notes/" + note)
	id := essai.Trouver(t, p, `href="/joints/(\d+)/voir`)
	_, v := marie.Get("/joints/" + id + "/voir")
	if !strings.Contains(v, `<img src="/joints/`+id+`/courriel/1" alt="chat.png"`) || !strings.Contains(v, `/courriel/2" download hx-boost="false">`) ||
		!strings.Contains(v, `/courriel/3" download hx-boost="false">`) {
		t.Fatalf("visionneuse :\n%s", v)
	}
	lire := func(num string) *http.Response {
		rep, err := marie.C.Get(srv.URL + "/joints/" + id + "/courriel/" + num)
		if err != nil {
			t.Fatal(err)
		}
		rep.Body.Close()
		return rep
	}
	if rep := lire("1"); rep.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(rep.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("image : %v", rep.Header)
	}
	// La page web jointe, et une « image » qui n'en est pas une : téléchargées.
	for _, n := range []string{"2", "3"} {
		if rep := lire(n); rep.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(rep.Header.Get("Content-Disposition"), "attachment") ||
			rep.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("pièce %s : %v", n, rep.Header)
		}
	}
	if rep := lire("9"); rep.StatusCode != http.StatusNotFound {
		t.Fatalf("rang inconnu : %d", rep.StatusCode)
	}
}

// Images d'Internet d'un courriel (QR code d'un billet) : à leur place,
// montrées seulement après « Afficher les images », dans une page chargée
// en entier dont la politique de sécurité permet les images HTTPS (et
// rien d'autre).
func TestCourrielImagesInternet(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/notes", map[string]string{"titre": "Sortie", "texte": "x"})
	_, p := marie.Get("/notes")
	note := essai.Trouver(t, p, `href="/notes/(\d+)">\s*<h3>Sortie</h3>`)
	eml := "From: billets@exemple.fr\r\nSubject: Billet\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
		`<p>Votre billet</p><img src="https://exemple.fr/qr.png?t=1&amp;x=2" alt="QR code"><p>Fin</p>` + "\r\n"
	if code, _ := marie.PostFichiers("/joints/notes/"+note, nil, essai.Fichier{Champ: "fichier", Nom: "billet.eml", Contenu: []byte(eml)}); code != 200 {
		t.Fatalf("envoi : %d", code)
	}
	_, p = marie.Get("/notes/" + note)
	id := essai.Trouver(t, p, `href="/joints/(\d+)/voir`)
	lire := func(chemin string, htmx bool) (*http.Response, string) {
		req, _ := http.NewRequest("GET", srv.URL+chemin, nil)
		if htmx {
			req.Header.Set("HX-Request", "true")
			req.Header.Set("HX-Boosted", "true")
		}
		rep, err := marie.C.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rep.Body)
		rep.Body.Close()
		return rep, string(b)
	}
	// Sans demande : le nom de l'image à sa place, aucune image d'Internet.
	rep, v := lire("/joints/"+id+"/voir?retour=/notes/"+note, false)
	if !strings.Contains(v, `<span class="image-masquee">🖼️ QR code</span>`) || strings.Contains(v, "https://exemple.fr") ||
		!strings.Contains(v, `href="/joints/`+id+`/voir?images=1&amp;retour=%2Fnotes%2F`+note+`" hx-boost="false">🖼️ Afficher les images d'Internet (1)`) ||
		strings.Contains(rep.Header.Get("Content-Security-Policy"), "https:") {
		t.Fatalf("sans images :\n%s", v)
	}
	// Demandées : l'image à sa place, politique avec les images HTTPS.
	rep, v = lire("/joints/"+id+"/voir?images=1&retour=/notes/"+note, false)
	csp := rep.Header.Get("Content-Security-Policy")
	if !strings.Contains(v, `<div class="morceau-courriel">Votre billet</div><img class="image-internet" src="https://exemple.fr/qr.png?t=1&amp;x=2" alt="QR code"`) ||
		!strings.Contains(v, `hx-history="false"`) || !strings.Contains(v, `>🚫 Masquer les images d'Internet`) ||
		!strings.Contains(csp, "img-src 'self' data: https:;") || !strings.Contains(csp, "script-src 'self';") {
		t.Fatalf("avec images (%s) :\n%s", csp, v)
	}
	// Par htmx (la politique de la page d'avant resterait) : pas d'image.
	rep, v = lire("/joints/"+id+"/voir?images=1", true)
	if strings.Contains(v, "https://exemple.fr") || strings.Contains(rep.Header.Get("Content-Security-Policy"), "https:") {
		t.Fatalf("htmx :\n%s", v)
	}
}
