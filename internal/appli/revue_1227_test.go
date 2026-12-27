// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"familycocon/internal/config"
	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

// Tests des corrections de la revue du 27/12/2026 (lot socle).

// Un code de secours a des lettres : un champ au clavier normal est proposé
// (le champ à 6 chiffres n'ouvre qu'un pavé numérique sur téléphone).
func TestCodeDeSecoursClavier(t *testing.T) {
	a, srv, _ := familleTest(t)
	if _, err := a.DB.Exec(`UPDATE membres SET totp = 'JBSWY3DPEHPK3PXP' WHERE identifiant = 'marie'`); err != nil {
		t.Fatal(err)
	}
	page := connexionMotDePasse(t, nouveauNavigateur(t, srv), "marie", "un grand nid douillet")
	champs := regexp.MustCompile(`<input[^>]*name="code"[^>]*>`).FindAllString(page, -1)
	if len(champs) == 0 {
		t.Fatalf("page de vérification attendue : %s", page)
	}
	for _, c := range champs {
		if !strings.Contains(c, `inputmode="numeric"`) {
			return
		}
	}
	t.Fatalf("aucun champ où taper des lettres : %q", champs)
}

// La date de naissance se compare au jour de la famille, pas à celui de Greenwich.
func TestNaissanceJourDeLaFamille(t *testing.T) {
	a, _, n := familleTest(t)
	// À toute heure, un des deux fuseaux n'est pas au même jour que Greenwich.
	for _, fuseau := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		if _, err := a.DB.Exec(`UPDATE familles SET fuseau = ?`, fuseau); err != nil {
			t.Fatal(err)
		}
		lieu, err := time.LoadLocation(fuseau)
		if err != nil {
			t.Fatal(err)
		}
		for ecart, attendu := range map[int]int{0: http.StatusOK, 1: http.StatusBadRequest} {
			n.get("/moi")
			jour := time.Now().In(lieu).AddDate(0, 0, ecart).Format("2006-01-02")
			if code, _ := n.post("/moi/profil", map[string]string{"prenom": "Marie", "naissance": jour}); code != attendu {
				t.Errorf("%s, naissance à J+%d : %d, attendu %d", fuseau, ecart, code, attendu)
			}
		}
	}
}

// Deux familles dont l'heure des rappels diffère : chacune reçoit l'alerte
// de sauvegarde une seule fois.
func TestAlerteSauvegardeDeuxFamilles(t *testing.T) {
	a := nouvelleAppTest(t, map[string]string{"FC_INSCRIPTIONS": "ouverte"})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	recus := map[string]int{}
	a.Push.envoyer = func(_ context.Context, ab *webpush.Abonnement, _ []byte, _ webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		recus[ab.Adresse[strings.LastIndex(ab.Adresse, "/")+1:]]++
		return nil
	}
	dec := func(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }
	for _, nom := range []string{"marie", "paul"} {
		if code, _ := nouveauNavigateur(t, srv).post("/inscription", map[string]string{
			"famille": "Famille", "prenom": nom, "identifiant": nom,
			"mdp": "un grand nid douillet", "mdp2": "un grand nid douillet",
		}); code != http.StatusOK {
			t.Fatalf("inscription de %s : %d", nom, code)
		}
		var ab struct {
			Endpoint string
			Keys     struct{ P256dh, Auth string } // base64
		}
		if err := json.Unmarshal([]byte(abonnementFactice(t, nom)), &ab); err != nil {
			t.Fatal(err)
		}
		if err := a.Q.Abonner(ctx, donnees.AbonnerParams{MembreID: membreID(t, a, nom), Adresse: ab.Endpoint, P256dh: dec(ab.Keys.P256dh), Auth: dec(ab.Keys.Auth), CreeLe: time.Now().Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.DB.Exec(`UPDATE familles SET heure_rappels = 12 WHERE id = (SELECT max(id) FROM familles)`); err != nil {
		t.Fatal(err)
	}
	a.Config.Inscriptions = config.InscriptionPremiere // refermées après coup
	for nuit := 1; nuit <= 2; nuit++ {
		a.prevenirParents(ctx, "⚠️ essai")
		for h := 8; h <= 16; h++ { // de 9 h à 17 h à Paris
			a.envoyerAlerte(ctx, time.Date(2026, 12, 20+nuit, h, 0, 0, 0, time.UTC))
		}
		time.Sleep(300 * time.Millisecond) // l'envoi se fait à part
		mu.Lock()
		if recus["marie"] != nuit || recus["paul"] != nuit {
			t.Errorf("nuit %d : alertes reçues %v", nuit, recus)
		}
		mu.Unlock()
	}
}

// Un ado qui a son mot de passe n'a pas de code PIN : le formulaire, toujours
// refusé, n'est pas proposé.
func TestPasDePinPourUnCompteAMotDePasse(t *testing.T) {
	a, _, n := familleTest(t)
	n.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	var lea int64
	if err := a.DB.QueryRow(`SELECT id FROM membres WHERE nom = 'Léa'`).Scan(&lea); err != nil {
		t.Fatal(err)
	}
	formulaire := `action="/famille/membres/` + strconv.FormatInt(lea, 10) + `/pin"`
	if _, page := n.get("/famille"); !strings.Contains(page, formulaire) {
		t.Fatal("changement de code PIN absent pour un enfant")
	}
	if _, err := a.DB.Exec(`UPDATE membres SET identifiant = 'lea', mdp = 'x', pin = NULL WHERE id = ?`, lea); err != nil {
		t.Fatal(err)
	}
	if _, page := n.get("/famille"); strings.Contains(page, formulaire) {
		t.Fatal("changement de code PIN proposé à un compte à mot de passe")
	}
}

// L'appareil de confiance s'use : son cookie est reposé à chaque connexion
// réussie (parent ou enfant). Sinon la tablette des enfants n'était plus
// reconnue 400 jours après la première fois, même utilisée tous les jours.
func TestCookieAppareilProlonge(t *testing.T) {
	_, srv, n := familleTest(t)
	n.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	u, _ := url.Parse(srv.URL)
	var appareil string
	for _, ck := range n.c.Jar.Cookies(u) {
		if strings.HasSuffix(ck.Name, "fc_appareil") {
			appareil = ck.Value
		}
	}
	if appareil == "" {
		t.Fatal("appareil de confiance non marqué")
	}
	n.c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for chemin, champs := range map[string]url.Values{
		"/connexion":          {"identifiant": {"marie"}, "mdp": {"un grand nid douillet"}},
		"/connexion/enfant/2": {"pin": {"1234"}},
	} {
		rep, err := n.c.PostForm(srv.URL+chemin, champs)
		if err != nil {
			t.Fatal(err)
		}
		rep.Body.Close()
		if rep.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s : %d", chemin, rep.StatusCode)
		}
		prolonge := false
		for _, ck := range rep.Cookies() {
			if strings.HasSuffix(ck.Name, "fc_appareil") && ck.Value == appareil && ck.MaxAge >= 399*24*3600 {
				prolonge = true
			}
		}
		if !prolonge {
			t.Errorf("%s : cookie d'appareil non prolongé", chemin)
		}
	}
}
