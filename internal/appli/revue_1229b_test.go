// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

func TestRevuePushReessaye(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	a.Push.attentes = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	var essais atomic.Int32
	a.Push.envoyer = func(context.Context, *webpush.Abonnement, []byte, webpush.Options) error {
		if essais.Add(1) == 1 {
			return errors.New("dial tcp: lookup fcm.googleapis.com: no such host") // box pas encore repartie
		}
		return nil
	}
	marie.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode >= 300 {
		t.Fatal(err, rep)
	}
	a.AjouterEcheances("", func(_ context.Context, _ donnees.Famille, debut, _ time.Time) ([]Echeance, error) {
		return []Echeance{{Jour: debut, Titre: "Vaccin de Rex", Emoji: "🐾"}}, nil
	})
	var f donnees.Famille
	f, err := a.Q.FamilleParID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// 9 h : rappel du matin, l'envoi échoue. Puis les heures suivantes, jusqu'à 19 h.
	// Demain : un rappel d'hier ne serait plus réessayé.
	j := time.Now().In(lieuFamille(f)).AddDate(0, 0, 1)
	for h := 9; h < 20; h++ {
		a.envoyerRappelsA(ctx, time.Date(j.Year(), j.Month(), j.Day(), h, 0, 0, 0, lieuFamille(f)), true)
	}
	for range 300 {
		if essais.Load() >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := essais.Load(); n < 2 {
		t.Fatalf("%d essai : le rappel du jour est perdu, jamais réessayé", n)
	}
}

func TestRevueCopierNouveauxContinue(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "pieces")
	_ = os.MkdirAll(filepath.Join(src, "1"), 0o750)
	// « a.jpg » illisible (secteur abîmé, droits…) ; b et c sont bons.
	if err := os.Symlink("/nulle/part", filepath.Join(src, "1", "a.jpg")); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"b.jpg", "c.jpg"} {
		_ = os.WriteFile(filepath.Join(src, "1", n), []byte("photo"), 0o600)
	}
	for nuit := 1; nuit <= 3; nuit++ {
		_, _ = CopierNouveaux(src, dst)
	}
	for _, n := range []string{"b.jpg", "c.jpg"} {
		if _, err := os.Stat(filepath.Join(dst, "1", n)); err != nil {
			t.Errorf("%s jamais sauvegardée", n)
		}
	}
}

// FC_SAUVEGARDE_HEURE=non : restauration d'une vieille base par erreur, puis
// retour à l'ancienne base (« .avant-restauration-… »).
func TestRevueRetourArrierePhotos(t *testing.T) {
	a := nouvelleAppTest(t, map[string]string{"FC_SAUVEGARDE_HEURE": "non"})
	ctx := context.Background()
	f, err := a.Q.CreerFamille(ctx, donnees.CreerFamilleParams{Nom: "Nid", Fuseau: "Europe/Paris", Devise: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(a.DossierPieces(), "1", "photo.jpg")
	_ = os.MkdirAll(filepath.Dir(photo), 0o750)
	_ = os.WriteFile(photo, []byte("photo"), 0o600)
	hier := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(photo, hier, hier)
	// La base restaurée (plus ancienne) ne cite pas la photo : démarrage du serveur.
	a.RemettrePieces(ctx)
	a.Menage(ctx)
	// Retour à la bonne base, qui la cite : second démarrage.
	if _, err := a.Q.AjouterJoint(ctx, donnees.AjouterJointParams{FamilleID: f.ID, Module: "notes", ObjetID: 1, Nom: "photo.jpg", Type: "image/jpeg", Taille: 5, Fichier: "photo.jpg"}); err != nil {
		t.Fatal(err)
	}
	a.RemettrePieces(ctx)
	if _, err := os.Stat(photo); err != nil {
		t.Fatalf("photo perdue pour toujours : %v", err)
	}
}

// Serveur éteint 15 jours (vacances) : une base gardée cite encore une photo
// effacée de l'appli juste avant ; sa copie doit rester aussi.
func TestRevuePhotosDesBasesGardees(t *testing.T) {
	a := nouvelleAppTest(t, map[string]string{"FC_SAUVEGARDE_GARDER": "7"})
	dossier := filepath.Join(a.Config.Donnees, "sauvegardes")
	il := func(j int) time.Time { return time.Now().AddDate(0, 0, -j) }
	vieille := filepath.Join(dossier, "auto-"+il(16).Format("20060102")+"-033000.db") // cite la photo
	copie := filepath.Join(dossier, "pieces-effacees", il(15).Format("2006-01-02"), "1", "photo.jpg")
	_ = os.MkdirAll(filepath.Dir(copie), 0o750)
	_ = os.WriteFile(vieille, []byte("base"), 0o600)
	_ = os.WriteFile(copie, []byte("photo"), 0o600)
	a.sauvegarder(context.Background(), dossier) // première nuit au retour
	if _, err := os.Stat(vieille); err != nil {
		t.Skip("la vieille base est partie aussi")
	}
	if _, err := os.Stat(copie); err != nil {
		t.Fatal("la base d'il y a 16 jours est gardée, mais sa photo est effacée de la sauvegarde")
	}
}

// Un résumé (soir, semaine) raté est réessayé aussi ; l'activité, non.
func TestRevueResumeReessaye(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	a.Push.attentes = []time.Duration{time.Millisecond}
	essais := make(chan string, 20)
	a.Push.envoyer = func(_ context.Context, _ *webpush.Abonnement, _ []byte, o webpush.Options) error {
		essais <- o.Groupe
		return errors.New("service injoignable")
	}
	marie.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode >= 300 {
		t.Fatal(err, rep)
	}
	if _, err := a.DB.Exec("UPDATE membres SET push_modules = 'soir,semaine,courses'"); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		module string
		essais int
	}{{moduleSoir, 2}, {moduleSemaine, 2}, {"courses", 1}} {
		a.Push.annoncer(annonce{famille: 1, module: x.module, texte: "x", toujours: x.module != "courses", pour: []int64{1}})
		n := 0
		for fini := false; !fini; {
			select {
			case <-essais:
				n++
			case <-time.After(400 * time.Millisecond):
				fini = true
			}
		}
		if n != x.essais {
			t.Errorf("%s : %d essais, attendu %d", x.module, n, x.essais)
		}
	}
}
