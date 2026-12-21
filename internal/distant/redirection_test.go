// SPDX-License-Identifier: GPL-3.0-or-later

package distant

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"familycocon/internal/config"
)

// Le stockage répond « allez ailleurs » : la sauvegarde ne suit pas.
func TestRedirectionRefusee(t *testing.T) {
	ailleurs := 0
	autre := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ailleurs++ }))
	defer autre.Close()
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, autre.URL+"/vol", http.StatusTemporaryRedirect)
	}))
	defer s3.Close()
	dir := t.TempDir()
	base := filepath.Join(dir, "base.db")
	if err := os.WriteFile(base, []byte("contenu"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &config.S3{Adresse: s3.URL, Seau: "c", Region: "r", CleAcces: "essai", Secret: "essai"}
	if _, err := Envoyer(t.Context(), s, make([]byte, 32), base, dir, nil); err == nil {
		t.Fatal("redirection prise pour un envoi réussi")
	}
	if ailleurs != 0 {
		t.Fatalf("%d requêtes envoyées à l'autre serveur", ailleurs)
	}
}
