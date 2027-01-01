// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/mfa/fauxcle"
)

const mdpMarie = "un grand nid douillet"

// connecterCle : statut d'une connexion par passkey seule.
func connecterCle(t *testing.T, n *navigateur, cle *fauxcle.Cle) int {
	t.Helper()
	_, opts := n.json("GET", "/connexion/passkey/defi", nil)
	client, aut, sig := cle.Signer(opts["challenge"])
	c, _ := n.json("POST", "/connexion/passkey", map[string]string{"id": b64t(cle.Identifiant), "clientDataJSON": client, "authenticatorData": aut, "signature": sig})
	return c
}

// Remplacer une passkey P-256 : mot de passe avant la création, l'ancienne
// retirée seulement quand la nouvelle, plus solide, est enregistrée.
func TestRemplacerPasskey(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx := context.Background()
	vieille := ajouterPasskeyTest(t, marie, mdpMarie)
	id := membreID(t, a, "marie")
	lire := func() (int64, int64, string) {
		t.Helper()
		cles, err := a.Q.PasskeysMembre(ctx, id)
		if err != nil || len(cles) != 1 {
			t.Fatalf("%d passkeys, une attendue (%v)", len(cles), err)
		}
		return cles[0].ID, cles[0].Algorithme, cles[0].Nom
	}
	num, _, _ := lire()
	chemin := "/moi/securite/passkeys/" + strconv.FormatInt(num, 10) + "/remplacer/defi"
	_, page := marie.get("/moi/securite")
	for _, attendu := range []string{"P-256", "à remplacer avant fin 2027", `data-passkey="remplacer"`} {
		if !strings.Contains(page, attendu) {
			t.Errorf("page Sécurité sans « %s »", attendu)
		}
	}

	// Mauvais mot de passe : pas de défi, donc rien n'est créé sur l'appareil.
	if c, v := marie.json("POST", chemin, map[string]string{"mdp": "faux"}); c != http.StatusBadRequest || v["challenge"] != "" {
		t.Fatalf("défi donné sans mot de passe : %d", c)
	}
	if c, _ := marie.json("POST", "/moi/securite/passkeys/999999/remplacer/defi", map[string]string{"mdp": mdpMarie}); c != http.StatusNotFound {
		t.Fatalf("passkey inconnue : %d", c)
	}
	remplacer := func(alg int) (int, *fauxcle.Cle) {
		t.Helper()
		c, opts := marie.json("POST", chemin, map[string]string{"mdp": mdpMarie})
		if c != 200 || opts["challenge"] == "" {
			t.Fatalf("options de remplacement : %d %v", c, opts)
		}
		cle := fauxcle.Nouvelle(alg, domaineTest, origineTest)
		client, att := cle.Creer(opts["challenge"])
		c, _ = marie.json("POST", "/moi/securite/passkeys", map[string]string{"clientDataJSON": client, "attestationObject": att})
		return c, cle
	}
	// Encore du P-256 : refusé, l'ancienne reste et marche.
	if c, _ := remplacer(-7); c != http.StatusBadRequest {
		t.Fatalf("remplacée par une clé pas plus solide : %d", c)
	}
	if n, _, _ := lire(); n != num {
		t.Fatal("ancienne passkey perdue")
	}
	if c := connecterCle(t, nouveauNavigateur(t, srv), vieille); c != 200 {
		t.Fatalf("ancienne passkey refusée : %d", c)
	}
	// ML-DSA : l'ancienne est retirée, le nom est gardé.
	c, neuve := remplacer(-49)
	if c != http.StatusNoContent {
		t.Fatalf("remplacement : %d", c)
	}
	if n, alg, nom := lire(); n == num || alg != -49 || nom != "Téléphone" {
		t.Fatalf("après remplacement : %d %d %q", n, alg, nom)
	}
	if c := connecterCle(t, nouveauNavigateur(t, srv), neuve); c != 200 {
		t.Fatalf("nouvelle passkey refusée : %d", c)
	}
	if c := connecterCle(t, nouveauNavigateur(t, srv), vieille); c == 200 {
		t.Fatal("ancienne passkey encore acceptée")
	}
	_, page = marie.get("/moi/securite")
	if !strings.Contains(page, "post-quantique") || strings.Contains(page, "à remplacer avant") || strings.Contains(page, `data-passkey="remplacer"`) {
		t.Error("la nouvelle passkey est encore dite à remplacer")
	}
}

// Un défi d'ajout simple ne dispense pas du mot de passe, même demandé après
// un remplacement commencé ; et on ne remplace pas la passkey d'un autre.
func TestRemplacerPasskeySansContourner(t *testing.T) {
	a, srv, marie := familleTest(t)
	ajouterPasskeyTest(t, marie, mdpMarie)
	cles, _ := a.Q.PasskeysMembre(context.Background(), membreID(t, a, "marie"))
	chemin := "/moi/securite/passkeys/" + strconv.FormatInt(cles[0].ID, 10) + "/remplacer/defi"
	if c, _ := marie.json("POST", chemin, map[string]string{"mdp": mdpMarie}); c != 200 {
		t.Fatal(c)
	}
	_, opts := marie.json("GET", "/moi/securite/passkeys/defi", nil)
	client, att := fauxcle.Nouvelle(-49, domaineTest, origineTest).Creer(opts["challenge"])
	if c, _ := marie.json("POST", "/moi/securite/passkeys", map[string]string{"clientDataJSON": client, "attestationObject": att}); c != http.StatusBadRequest {
		t.Fatalf("passkey ajoutée sans mot de passe : %d", c)
	}
	marie.get("/famille")
	_, page := marie.post("/famille/invitations", map[string]string{"role": "parent", "mdp": mdpMarie})
	lien := regexp.MustCompile(`/invitation/[A-Za-z0-9_-]{43}`).FindString(page)
	thomas := nouveauNavigateur(t, srv)
	thomas.post(lien, map[string]string{"prenom": "Thomas", "identifiant": "thomas", "mdp": "le papa du nid", "mdp2": "le papa du nid"})
	_, page = thomas.get("/moi/securite")
	thomas.jetonHtmx(page)
	if c, _ := thomas.json("POST", chemin, map[string]string{"mdp": "le papa du nid"}); c != http.StatusNotFound {
		t.Fatalf("passkey d'un autre : %d", c)
	}
}
