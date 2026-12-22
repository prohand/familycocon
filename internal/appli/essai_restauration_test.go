// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"familycocon/internal/config"
	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

// Essai de restauration : fait après la sauvegarde de la nuit, une fois par
// semaine, montré aux parents, sans rien laisser sur le disque.
func TestEssaiRestauration(t *testing.T) {
	a, _, marie := familleTest(t)
	paris, err := time.LoadLocation("Europe/Paris") // la page est à l'heure de la famille
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	dossier := filepath.Join(a.Config.Donnees, "sauvegardes")
	if _, page := marie.get("/famille"); !strings.Contains(page, "Essai de restauration") || !strings.Contains(page, "pas encore") {
		t.Fatal("ligne « Essai de restauration » absente avant le premier essai")
	}
	a.sauvegarder(ctx, dossier)
	e, ok := a.dernierEssai(ctx)
	if !ok || !e.OK || e.Erreur != "" {
		t.Fatalf("premier essai : %v %+v", ok, e)
	}
	if _, err := os.Stat(filepath.Join(dossier, "essai")); err == nil {
		t.Error("dossier d'essai resté")
	}
	if _, page := marie.get("/famille"); !strings.Contains(page, "✅ "+DateLongue(time.Now().In(paris))) {
		t.Error("essai réussi pas montré")
	}

	// Moins d'une semaine après : pas de nouvel essai ; plus : si.
	noter := func(e etatEssai) {
		b, _ := json.Marshal(e)
		if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleEssai, Valeur: b}); err != nil {
			t.Fatal(err)
		}
	}
	abimee := filepath.Join(dossier, "abimee.db")
	if err := os.WriteFile(abimee, []byte("SQLite format 3\x00 abîmée"), 0o600); err != nil {
		t.Fatal(err)
	}
	recent := etatEssai{Le: time.Now().Add(-6 * 24 * time.Hour).Unix(), OK: true}
	noter(recent)
	a.essayerSiBesoin(ctx, dossier, abimee, "")
	if e, _ := a.dernierEssai(ctx); e != recent {
		t.Errorf("essai refait trop tôt : %+v", e)
	}
	noter(etatEssai{Le: time.Now().Add(-essaiTousLes).Unix(), OK: true})
	a.essayerSiBesoin(ctx, dossier, abimee, "")
	e, _ = a.dernierEssai(ctx)
	if e.OK || e.Erreur == "" || strings.Contains(e.Erreur, dossier) {
		t.Errorf("sauvegarde abîmée : %+v", e)
	}
	if _, page := marie.get("/famille"); !strings.Contains(page, "ne se restaure pas") {
		t.Error("échec pas montré aux parents")
	}
	// Après un échec : nouvel essai dès la sauvegarde suivante.
	a.sauvegarder(ctx, dossier)
	if e, _ := a.dernierEssai(ctx); !e.OK {
		t.Errorf("essai pas refait après un échec : %+v", e)
	}
}

// Serveur neuf, sans famille : pas de fausse alerte.
func TestEssaiRestaurationSansFamille(t *testing.T) {
	a := nouvelleAppTest(t, nil)
	a.sauvegarder(t.Context(), filepath.Join(a.Config.Donnees, "sauvegardes"))
	if e, ok := a.dernierEssai(t.Context()); ok {
		t.Errorf("essai sur une base vide : %+v", e)
	}
}

// Copie S3 : retéléchargée et déchiffrée. Une clé qui n'a que le droit
// d'écrire n'est pas une panne ; un fichier abîmé, si.
func TestEssaiRestaurationDistante(t *testing.T) {
	a, _, _ := familleTest(t)
	ctx := t.Context()
	var recu []byte
	code := http.StatusOK
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			recu, _ = io.ReadAll(r.Body)
			return
		}
		w.WriteHeader(code)
		w.Write(recu)
	}))
	defer s3.Close()
	a.Config.S3 = &config.S3{Adresse: s3.URL, Region: "fr-par", Seau: "cocon", CleAcces: "AK", Secret: "essai"}
	a.Config.CleSauvegarde = make([]byte, 32)
	rand.Read(a.Config.CleSauvegarde)
	dossier := filepath.Join(a.Config.Donnees, "sauvegardes")
	oublier := func() {
		if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleEssai, Valeur: []byte("{}")}); err != nil {
			t.Fatal(err)
		}
	}
	a.sauvegarder(ctx, dossier)
	if e, _ := a.dernierEssai(ctx); !e.OK || len(recu) == 0 {
		t.Fatalf("copie distante : %+v", e)
	}
	oublier()
	code = http.StatusForbidden
	a.sauvegarder(ctx, dossier)
	if e, _ := a.dernierEssai(ctx); !e.OK {
		t.Errorf("clé sans droit de lecture prise pour une panne : %+v", e)
	}
	oublier()
	code = http.StatusNotFound
	a.sauvegarder(ctx, dossier)
	if e, _ := a.dernierEssai(ctx); e.OK || !strings.Contains(e.Erreur, "hors de la maison") {
		t.Errorf("copie absente pas signalée : %+v", e)
	}
}

// L'alerte part le matin, une seule fois, aux parents seulement.
func TestAlerteSauvegarde(t *testing.T) {
	a, _, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var recus []string
	a.Push.envoyer = func(_ context.Context, ab *webpush.Abonnement, corps []byte, _ webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		recus = append(recus, ab.Adresse+" "+string(corps))
		return nil
	}
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	dec := func(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }
	for membre, nom := range map[int64]string{1: "marie", 2: "lea"} {
		var ab struct {
			Endpoint string
			Keys     struct{ P256dh, Auth string } // base64
		}
		if err := json.Unmarshal([]byte(abonnementFactice(t, nom)), &ab); err != nil {
			t.Fatal(err)
		}
		if err := a.Q.Abonner(ctx, donnees.AbonnerParams{MembreID: membre, Adresse: ab.Endpoint, P256dh: dec(ab.Keys.P256dh), Auth: dec(ab.Keys.Auth), CreeLe: time.Now().Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	a.prevenirParents(ctx, "⚠️ essai")
	nuit := time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)
	a.envoyerAlerte(ctx, nuit)
	if b, _ := a.Q.LireServeur(ctx, cleAlerte); string(b) != "⚠️ essai" {
		t.Fatalf("alerte partie la nuit : %q", b)
	}
	a.envoyerAlerte(ctx, nuit.Add(6*time.Hour))
	a.envoyerAlerte(ctx, nuit.Add(7*time.Hour))
	time.Sleep(300 * time.Millisecond) // l'envoi se fait à part
	mu.Lock()
	defer mu.Unlock()
	if len(recus) != 1 || !strings.Contains(recus[0], "essai") || !strings.Contains(recus[0], "/marie ") {
		t.Fatalf("alerte du matin : %q", recus)
	}
}
