// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestRevueTelechargementLent(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Contrat", "texte": "x"})
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("0123456789abcdef"), 9<<20/16)...)
	marie.Get("/notes/1")
	marie.Htmx = true
	if code, p := marie.PostFichiers("/joints/notes/1", nil, essai.Fichier{Champ: "fichier", Nom: "contrat.pdf", Contenu: pdf}); code >= 300 {
		t.Fatal(code, p)
	}
	// Le vrai serveur (cmd/familycocon) a WriteTimeout = 60 s ; ici 2 s, et un
	// téléphone qui met 4 s à lire 9 Mo.
	lent := httptest.NewUnstartedServer(a.Handler())
	lent.Config.WriteTimeout = 2 * time.Second
	lent.Start()
	defer lent.Close()
	req, _ := http.NewRequest("GET", lent.URL+"/joints/1/contrat.pdf", nil)
	for _, ck := range marie.C.Jar.Cookies(req.URL) {
		req.AddCookie(ck)
	}
	rep, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	lu := 0
	tampon := make([]byte, 256<<10)
	for {
		n, err := io.ReadFull(rep.Body, tampon)
		lu += n
		if err == io.EOF || (err == io.ErrUnexpectedEOF && lu == len(pdf)) {
			break
		}
		if err != nil {
			t.Fatalf("statut %d, fichier coupé : %d octets sur %d (%v)", rep.StatusCode, lu, len(pdf), err)
		}
		time.Sleep(110 * time.Millisecond)
	}
	if lu != len(pdf) {
		t.Fatalf("lu %d sur %d", lu, len(pdf))
	}
}

// Envoi sans fichier (formulaire simple) : refus clair, pas une erreur 500.
func TestRevueJointSansFichier(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Contrat", "texte": "x"})
	marie.Get("/notes/1")
	if code, _ := marie.Post("/joints/notes/1", map[string]string{"retour": "/notes/1"}); code != http.StatusBadRequest {
		t.Errorf("sans fichier : %d", code)
	}
}
