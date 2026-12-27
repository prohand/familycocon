// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Une date d'une autre année montre l'année.
func TestDatesAutreAnnee(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	maintenant := time.Date(2026, 12, 27, 10, 0, 0, 0, paris)
	if d := dateCourte(time.Date(2025, 11, 22, 9, 0, 0, 0, paris), maintenant); d != "22 novembre 2025" {
		t.Errorf("note de l'an passé : %q", d)
	}
	if d := dateCourte(time.Date(2026, 11, 22, 9, 0, 0, 0, paris), maintenant); d != "22 novembre" {
		t.Errorf("note de cette année : %q", d)
	}
	if q := quandRappel(time.Date(2028, 1, 5, 18, 0, 0, 0, paris), maintenant); q != "mercredi 05/01/2028 à 18:00" {
		t.Errorf("rappel d'une autre année : %q", q)
	}
}

// Le message du rappel est une phrase juste (« Rappel demain à… »).
func TestMessageRappel(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/notes", map[string]string{"titre": "Vaccin", "texte": "carnet"})
	_, page := marie.Get("/notes")
	id := essai.Trouver(t, page, `href="/notes/(\d+)"`)
	demain := essai.Maintenant().AddDate(0, 0, 1)
	_, page = marie.Post("/notes/"+id+"/rappel", map[string]string{"rappel": demain.Format("2006-01-02") + "T23:59"})
	essai.Trouver(t, page, `(Rappel demain à 23:59 ⏰)`)
}

// Note supprimée pendant l'envoi d'une photo : rien n'est rangé, surtout pas
// sur la note suivante qui a reçu le même numéro.
func TestPhotoNoteSupprimeePendantEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/notes", map[string]string{"titre": "Une", "texte": "un"})
	_, page := marie.Get("/notes")
	id := essai.Trouver(t, page, `href="/notes/(\d+)"`)
	n, _ := strconv.ParseInt(id, 10, 64)
	avant, err := a.Q.NoteParID(context.Background(), donnees.NoteParIDParams{ID: n, FamilleID: 1})
	if err != nil {
		t.Fatal(err)
	}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	// La première moitié part, la note est supprimée et une autre prend son
	// numéro, puis la seconde moitié arrive.
	lire, ecrire := io.Pipe()
	go func() {
		_, _ = ecrire.Write(img.Bytes()[:20])
		time.Sleep(300 * time.Millisecond) // le serveur a lu la note
		_, err := a.DB.Exec(`DELETE FROM notes WHERE id = ?`, n)
		if err == nil {
			_, err = a.DB.Exec(`INSERT INTO notes (id, famille_id, auteur_id, titre, cree_le, modifie_le) VALUES (?, 1, ?, 'Autre', ?, ?)`,
				n, avant.AuteurID, avant.CreeLe+5, avant.CreeLe+5)
		}
		if err != nil {
			t.Error(err)
		}
		_, _ = ecrire.Write(img.Bytes()[20:])
		ecrire.Close()
	}()
	req, _ := http.NewRequest("POST", srv.URL+"/notes/"+id+"/photos", lire)
	req.Header.Set("X-Jeton", marie.Jeton)
	req.Header.Set("HX-Request", "true")
	rep, err := marie.C.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusNotFound {
		t.Errorf("statut %d, 404 attendu", rep.StatusCode)
	}
	if k, _ := a.Q.CompterPhotosNote(context.Background(), n); k != 0 {
		t.Errorf("%d photo rangée sur une autre note", k)
	}
	if l, _ := filepath.Glob(filepath.Join(a.DossierPieces(), "*", "*")); len(l) != 0 {
		t.Errorf("fichiers restés : %v", l)
	}
}
