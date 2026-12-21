// SPDX-License-Identifier: GPL-3.0-or-later

package dehors

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// Le serveur ne doit pas pouvoir lire le réseau interne.
func TestAdressesInterdites(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:192.168.1.1", "255.255.255.255"} {
		if !AdresseInterdite(netip.MustParseAddr(a)) {
			t.Errorf("%s devrait être refusée", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "2a00:1450:4007:80e::200e", "91.198.174.192"} {
		if AdresseInterdite(netip.MustParseAddr(a)) {
			t.Errorf("%s devrait être permise", a)
		}
	}
	for lien, ok := range map[string]bool{"https://recettes.example/tarte#avis": true, "HTTP://club.example/c": true,
		"ftp://x.example/a": false, "file:///etc/passwd": false, "javascript:alert(1)": false, "http://192.168.1.10/": false,
		"http://localhost:8080/": false, "http://[::1]/": false, "": false, "https://x.example/" + strings.Repeat("a", LienMax): false} {
		if u, msg := Lien(lien, false); (msg == "") != ok || strings.Contains(u, "#") {
			t.Errorf("%.60q : %q %q", lien, u, msg)
		}
	}
}

// Contrôle à la connexion (nom ou redirection vers une adresse interne),
// taille bornée, code de réponse.
func TestLire(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gros":
			w.Write(make([]byte, 101))
		case "/boucle":
			http.Redirect(w, r, "/boucle", http.StatusFound)
		case "/ftp":
			http.Redirect(w, r, "ftp://x.example/", http.StatusFound)
		case "/non":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.Write(make([]byte, 100))
		}
	}))
	defer srv.Close()
	lire := func(local bool, chemin string) error {
		_, err := Lire(t.Context(), Client(local, 5*time.Second), srv.URL+chemin, "essai", "*/*", 100)
		return err
	}
	if err := lire(false, "/"); !errors.Is(err, ErrAdresseInterne) {
		t.Errorf("adresse locale acceptée : %v", err)
	}
	if err := lire(true, "/"); err != nil {
		t.Error(err)
	}
	if err := lire(true, "/gros"); !errors.Is(err, ErrTropGros) {
		t.Errorf("fichier trop gros accepté : %v", err)
	}
	for _, c := range []string{"/boucle", "/ftp", "/non"} {
		if err := lire(true, c); err == nil {
			t.Errorf("%s accepté", c)
		}
	}
}
