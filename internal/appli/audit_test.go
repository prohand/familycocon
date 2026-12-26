// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"familycocon/internal/donnees"
)

// Audit du 26/12/2026 : un test par point corrigé.

// Un inconnu ne fait pas garder plus de 16 Kio en mémoire par envoi.
func TestCorpsPublicBorne(t *testing.T) {
	a := nouvelleAppTest(t, nil)
	for chemin, attendu := range map[string]int64{
		"/connexion": TailleMaxPublic, "/connexion/enfant/1": TailleMaxPublic, "/connexion/passkey": TailleMaxPublic,
		"/inscription": TailleMaxPublic, "/invitation/abc": TailleMaxPublic, "/fete/abc": TailleMaxPublic,
		"/fetes": TailleMaxCorps, "/courses": TailleMaxCorps,
	} {
		var lu int64
		h := a.Envelopper(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			lu, _ = io.Copy(io.Discard, r.Body)
		}))
		r := httptest.NewRequest("POST", chemin, strings.NewReader(strings.Repeat("a", 2<<20)))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if lu != attendu {
			t.Errorf("%s : %d octets lus, attendu %d", chemin, lu, attendu)
		}
	}
}

// Des mots de passe ratés par un inconnu, depuis plusieurs adresses, ne
// bloquent pas la famille sur son appareil habituel ; l'appareil d'une autre
// famille, lui, n'y gagne rien.
func TestBlocageDepuisInternet(t *testing.T) {
	a := nouvelleAppTest(t, map[string]string{"FC_PROXYS": "127.0.0.0/8", "FC_INSCRIPTIONS": "ouverte"})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	inscrire := func(ident, ip string) *navigateur {
		n := nouveauNavigateur(t, srv)
		n.c.Transport = &depuis{ip}
		if code, _ := n.post("/inscription", map[string]string{"famille": "F", "prenom": "Marie", "identifiant": ident,
			"mdp": "un grand nid douillet", "mdp2": "un grand nid douillet"}); code != 200 {
			t.Fatalf("inscription de %s : %d", ident, code)
		}
		n.get("/")
		n.post("/deconnexion", nil)
		return n
	}
	marie, voisin := inscrire("marie", "192.0.2.50"), inscrire("voisin", "192.0.2.60")

	for i := range 3 {
		x := nouveauNavigateur(t, srv)
		x.c.Transport = &depuis{fmt.Sprintf("203.0.113.%d", i+1)}
		for range 8 {
			x.post("/connexion", map[string]string{"identifiant": "marie", "mdp": "faux"})
		}
	}
	bon := map[string]string{"identifiant": "marie", "mdp": "un grand nid douillet"}
	inconnu := nouveauNavigateur(t, srv)
	inconnu.c.Transport = &depuis{"203.0.113.99"}
	if code, _ := inconnu.post("/connexion", bon); code != http.StatusTooManyRequests {
		t.Errorf("appareil inconnu : %d, attendu 429", code)
	}
	if code, _ := voisin.post("/connexion", bon); code != http.StatusTooManyRequests {
		t.Errorf("appareil d'une autre famille : %d, attendu 429", code)
	}
	// Chez Marie aussi, les essais sont comptés (20 en 15 minutes).
	for i := range 19 {
		marie.c.Transport = &depuis{fmt.Sprintf("192.0.2.%d", 100+i/5)}
		if code, _ := marie.post("/connexion", map[string]string{"identifiant": "marie", "mdp": "faux"}); code != http.StatusUnauthorized {
			t.Fatalf("essai %d de Marie : %d", i+1, code)
		}
	}
	marie.c.Transport = &depuis{"192.0.2.50"}
	if code, p := marie.post("/connexion", bon); code != 200 || !strings.Contains(p, "Bonjour Marie") {
		t.Fatalf("Marie bloquée sur son appareil : %d", code)
	}
}

// depuis : envoie les requêtes comme si elles venaient de cette adresse.
type depuis struct{ ip string }

func (d *depuis) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Forwarded-For", d.ip)
	return http.DefaultTransport.RoundTrip(r)
}

func TestProxyNonDeclare(t *testing.T) {
	for _, c := range []struct {
		proxys, distante, xff string
		attendu               int
	}{
		{"", "172.18.0.2:1", "198.51.100.7", 1}, // proxy oublié : dit une seule fois
		{"172.16.0.0/12", "172.18.0.2:1", "198.51.100.7", 0},
		{"", "203.0.113.5:1", "198.51.100.7", 0}, // en-tête écrit par un inconnu
		{"", "192.168.1.5:1", "", 0},             // accès direct
	} {
		a := nouvelleAppTest(t, map[string]string{"FC_PROXYS": c.proxys})
		var journal bytes.Buffer
		a.Journal = slog.New(slog.NewTextHandler(&journal, nil))
		h := a.Envelopper(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		for range 3 {
			r := httptest.NewRequest("GET", "/connexion", nil)
			r.RemoteAddr = c.distante
			if c.xff != "" {
				r.Header.Set("X-Forwarded-For", c.xff)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
				t.Fatal("page de connexion proposée aux moteurs de recherche")
			}
		}
		if n := strings.Count(journal.String(), "FC_PROXYS"); n != c.attendu {
			t.Errorf("%+v : %d avertissement(s)", c, n)
		}
	}
	if ip := ipDirecte(&http.Request{RemoteAddr: "n'importe quoi"}); ip != (netip.Addr{}) {
		t.Errorf("adresse illisible : %s", ip)
	}
}

// Changer de mot de passe retire aussi les passkeys et le lien de
// l'agenda, seulement si c'est coché.
func TestMotDePasseRetireAcces(t *testing.T) {
	a, _, n := familleTest(t)
	ctx := context.Background()
	if _, p := n.get("/moi"); strings.Contains(p, `name="passkeys"`) || strings.Contains(p, `name="lien"`) {
		t.Fatal("cases proposées sans passkey ni lien")
	}
	ajouterPasskeyTest(t, n, "un grand nid douillet")
	if err := a.Q.PoserIcal(ctx, donnees.PoserIcalParams{MembreID: 1, FamilleID: 1, Empreinte: []byte("x"), CreeLe: 1}); err != nil {
		t.Fatal(err)
	}
	if _, p := n.get("/moi"); !strings.Contains(p, `name="passkeys"`) || !strings.Contains(p, `name="lien"`) {
		t.Fatal("cases absentes")
	}
	restent := func() (int64, bool) {
		k, _ := a.Q.CompterPasskeys(ctx, 1)
		_, err := a.Q.IcalMembre(ctx, 1)
		return k, err == nil
	}
	n.post("/moi/mdp", map[string]string{"actuel": "un grand nid douillet", "nouveau": "un autre nid douillet", "nouveau2": "un autre nid douillet"})
	if k, lien := restent(); k != 1 || !lien {
		t.Fatalf("retirés sans être cochés : %d passkey, lien %v", k, lien)
	}
	n.get("/moi")
	_, p := n.post("/moi/mdp", map[string]string{"actuel": "un autre nid douillet", "nouveau": "un grand nid douillet", "nouveau2": "un grand nid douillet", "passkeys": "1", "lien": "1"})
	if k, lien := restent(); k != 0 || lien || !strings.Contains(p, "passkeys retirées, lien de l&#39;agenda coupé") {
		t.Fatalf("pas retirés : %d passkey, lien %v", k, lien)
	}
}
