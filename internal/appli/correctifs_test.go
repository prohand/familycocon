// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// lecteurCompte : un corps de requête qui compte les octets lus.
type lecteurCompte struct {
	reste int64
	lus   atomic.Int64
}

func (l *lecteurCompte) Read(p []byte) (int, error) {
	if l.reste <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > l.reste {
		n = l.reste
	}
	for i := range p[:n] {
		p[i] = 'a'
	}
	l.reste -= n
	l.lus.Add(n)
	return int(n), nil
}

// cookiesDe : les cookies du navigateur de test, pour une requête faite à la main.
func cookiesDe(t *testing.T, n *navigateur) []*http.Cookie {
	t.Helper()
	u, err := url.Parse(n.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return n.c.Jar.Cookies(u)
}

// Un gros formulaire simple sans en-tête X-Jeton est refusé sans être lu
// (Go l'aurait gardé en entier en mémoire : 51 Mo → conteneur tué).
func TestCSRFGrosFormulaireNonLu(t *testing.T) {
	a, _, n := familleTest(t)
	const taille = 40 << 20
	corps := &lecteurCompte{reste: taille}
	req := httptest.NewRequest("POST", "/joints/notes/1", corps)
	req.ContentLength = taille
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, ck := range cookiesDe(t, n) {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("statut %d, 403 attendu", rec.Code)
	}
	if lus := corps.lus.Load(); lus > TailleMaxCorps {
		t.Fatalf("%d octets lus avant le refus", lus)
	}
	// Un petit formulaire classique passe toujours (jeton dans le champ).
	if code, _ := n.post("/moi/profil", map[string]string{"prenom": "Marie", "couleur": "2"}); code != 200 {
		t.Fatalf("formulaire classique refusé : %d", code)
	}
}

// Envoi de pièces jointes lent : le délai d'écriture est allongé aussi
// (sinon la pièce est enregistrée mais la réponse perdue).
func TestDelaiEcritureJoints(t *testing.T) {
	a := nouvelleAppTest(t, nil)
	a.Mux.HandleFunc("POST /joints/essai/1", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(700 * time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewUnstartedServer(a.Handler())
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	rep, err := http.Post(srv.URL+"/joints/essai/1", "multipart/form-data; boundary=x", strings.NewReader("--x--\r\n"))
	if err != nil {
		t.Fatalf("réponse perdue : %v", err)
	}
	defer rep.Body.Close()
	if b, _ := io.ReadAll(rep.Body); string(b) != "ok" {
		t.Fatalf("réponse %q", b)
	}
}

// Objet supprimé pendant l'envoi : la pièce n'est pas enregistrée (son id
// pourrait être redonné à un autre objet), le fichier est effacé.
func TestJointObjetSupprimePendantEnvoi(t *testing.T) {
	a, _, _ := familleTest(t)
	c := contexteDe(t, a, "marie")
	c.Actifs["essai"] = true
	existe := true
	a.AjouterJoints("essai", func(context.Context, *Contexte, int64) (bool, bool) { return existe, existe })
	corps := strings.NewReader("%PDF-1.4\n" + strings.Repeat("x", 600))
	existe = false // supprimé entre le début de l'envoi et l'enregistrement
	err := a.ajouterJoint(context.Background(), c, "essai", 7, "a.pdf", corps)
	if !errors.Is(err, errJointDisparu) {
		t.Fatalf("erreur %v, errJointDisparu attendue", err)
	}
	if statut, _ := messageJoint(err); statut != http.StatusNotFound {
		t.Fatalf("statut %d, 404 attendu", statut)
	}
	if n, _ := a.Q.CompterJointsObjet(context.Background(), donnees.CompterJointsObjetParams{FamilleID: c.Famille.ID, Module: "essai", ObjetID: 7}); n != 0 {
		t.Fatalf("%d pièce(s) enregistrée(s)", n)
	}
	fichiers, _ := filepath.Glob(filepath.Join(a.DossierPieces(), "*", "*"))
	if len(fichiers) != 0 {
		t.Fatalf("fichiers restés : %v", fichiers)
	}
	existe = true
	if err := a.ajouterJoint(context.Background(), c, "essai", 7, "a.pdf", strings.NewReader("%PDF-1.4\nbonjour")); err != nil {
		t.Fatalf("objet présent : %v", err)
	}
}

// Prendre : une valeur n'est rendue qu'une fois, même à des requêtes
// simultanées (défi de passkey à usage unique).
func TestPrendreUneSeuleFois(t *testing.T) {
	m := NouvelleMemoireCourte(100, 100)
	for tour := range 200 {
		cle := "defi" + strconv.Itoa(tour)
		m.Mettre("g", cle, tour, time.Minute)
		var gagnants atomic.Int32
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, ok := m.Prendre(cle); ok {
					gagnants.Add(1)
				}
			}()
		}
		wg.Wait()
		if g := gagnants.Load(); g != 1 {
			t.Fatalf("tour %d : valeur prise %d fois", tour, g)
		}
	}
}

// Nouveau code PIN d'un enfant : ses sessions ouvertes sont fermées.
func TestNouveauPinFermeSessions(t *testing.T) {
	a, _, n := familleTest(t)
	n.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234", "couleur": "3"})
	ctx := context.Background()
	lea, err := a.Q.MembresDeFamille(ctx, contexteDe(t, a, "marie").Famille.ID)
	if err != nil {
		t.Fatal(err)
	}
	var enfant donnees.Membre
	for _, m := range lea {
		if m.Role == RoleEnfant {
			enfant = m
		}
	}
	rec := httptest.NewRecorder()
	if err := a.OuvrirSession(ctx, rec, enfant); err != nil {
		t.Fatal(err)
	}
	jeton := rec.Result().Cookies()[0].Value
	n.get("/famille")
	if code, _ := n.post("/famille/membres/"+strconv.FormatInt(enfant.ID, 10)+"/pin", map[string]string{"pin": "9876"}); code != 200 {
		t.Fatalf("changement de code : %d", code)
	}
	if _, err := a.Q.SessionParEmpreinte(ctx, donnees.SessionParEmpreinteParams{Empreinte: Empreinte256(jeton), ExpireLe: time.Now().Unix()}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("session de l'enfant encore ouverte (%v)", err)
	}
}

// Deux blocs repliés coup sur coup : le second ne défait pas le premier
// (chaque requête partait de l'état lu à son début).
func TestBlocsRepliesSimultanes(t *testing.T) {
	a, _, _ := familleTest(t)
	perime := contexteDe(t, a, "marie") // lu avant les deux requêtes
	for _, bloc := range []string{"a-venir", "taches"} {
		req := httptest.NewRequest("POST", "/moi/accueil/replie", strings.NewReader("bloc="+bloc+"&replie=1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		a.blocReplie(rec, req, perime)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s : statut %d", bloc, rec.Code)
		}
	}
	if c := contexteDe(t, a, "marie"); !c.Replie("a-venir") || !c.Replie("taches") {
		t.Fatalf("blocs repliés : %q", c.Membre.AccueilReplies)
	}
}

// Passkeys : l'origine attendue est en minuscules, comme celle du navigateur.
func TestOrigineWebAuthnMinuscules(t *testing.T) {
	a := nouvelleAppTest(t, map[string]string{"FC_URL_PUBLIQUE": "https://Famille.Exemple.fr"})
	domaine, origine, possible := a.domaineWebAuthn()
	if domaine != "famille.exemple.fr" || origine != "https://famille.exemple.fr" || !possible {
		t.Fatalf("domaine %q, origine %q, possible %v", domaine, origine, possible)
	}
}

// Notifications : un appareil qui se réabonne compte comme récent, même
// s'il garde son ancien numéro (le téléphone principal n'est pas oublié au
// 11e appareil).
func TestReabonnementGarde(t *testing.T) {
	a, _, _ := familleTest(t)
	ctx := context.Background()
	membre := membreID(t, a, "marie")
	abonner := func(adresse string, le int64) {
		t.Helper()
		if err := a.Q.Abonner(ctx, donnees.AbonnerParams{MembreID: membre, Adresse: adresse, P256dh: []byte{1}, Auth: []byte{2}, CreeLe: le}); err != nil {
			t.Fatal(err)
		}
		if err := a.Q.GarderDerniersAbonnements(ctx, donnees.GarderDerniersAbonnementsParams{Membre: membre, Garder: 10}); err != nil {
			t.Fatal(err)
		}
	}
	abonner("https://push.exemple/principal", 1)
	for i := range 9 {
		abonner("https://push.exemple/"+strconv.Itoa(i), int64(2+i))
	}
	abonner("https://push.exemple/principal", 100) // réabonnement (même ligne)
	abonner("https://push.exemple/nouveau", 101)   // 11e appareil
	l, err := a.Q.AbonnementsFamille(ctx, donnees.AbonnementsFamilleParams{FamilleID: contexteDe(t, a, "marie").Famille.ID, Auteur: 0})
	if err != nil {
		t.Fatal(err)
	}
	adresses := map[string]bool{}
	for _, ab := range l {
		adresses[ab.Adresse] = true
	}
	if len(l) != 10 || !adresses["https://push.exemple/principal"] || adresses["https://push.exemple/0"] {
		t.Fatalf("%d abonnements : %v", len(l), adresses)
	}
}

// Restauration : les fichiers cités par la base sont remis depuis la
// sauvegarde ; ceux qu'elle ne cite plus sont effacés après 24 h ; un
// courriel dont le fichier manque montre « introuvable », pas une erreur.
func TestFichiersApresRestauration(t *testing.T) {
	a, _, _ := familleTest(t)
	ctx := context.Background()
	c := contexteDe(t, a, "marie")
	fam := strconv.FormatInt(c.Famille.ID, 10)
	ajouter := func(fichier string) donnees.PiecesJointe {
		t.Helper()
		p, err := a.Q.AjouterJoint(ctx, donnees.AjouterJointParams{FamilleID: c.Famille.ID, Module: "essai", ObjetID: 1, Nom: fichier,
			Type: "message/rfc822", Taille: 3, Fichier: fichier, CreeLe: time.Now().Unix()})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ecrire := func(chemin string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(chemin), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(chemin, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sauv := filepath.Join(a.Config.Donnees, "sauvegardes")
	ajouter("dans-sauvegarde.pdf")
	ecrire(filepath.Join(sauv, "pieces", fam, "dans-sauvegarde.pdf"))
	ajouter("efface.pdf")
	ecrire(filepath.Join(sauv, "pieces-effacees", "2026-12-01", fam, "efface.pdf"))
	perdu := ajouter("perdu.eml")
	// Fichiers que la base ne cite pas : un vieux (effacé), un récent (gardé).
	vieux := filepath.Join(a.DossierPieces(), fam, "orphelin.pdf")
	recent := filepath.Join(a.DossierPieces(), fam, "recent.pdf")
	ecrire(vieux)
	ecrire(recent)
	avant := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(vieux, avant, avant); err != nil {
		t.Fatal(err)
	}

	a.RemettrePieces(ctx)
	for _, nom := range []string{"dans-sauvegarde.pdf", "efface.pdf"} {
		if _, err := os.Stat(filepath.Join(a.DossierPieces(), fam, nom)); err != nil {
			t.Errorf("%s non remis : %v", nom, err)
		}
	}
	a.EffacerFichiersOrphelins(ctx, time.Now())
	if _, err := os.Stat(vieux); !errors.Is(err, os.ErrNotExist) {
		t.Error("vieux fichier orphelin gardé")
	}
	for _, nom := range []string{"recent.pdf", "dans-sauvegarde.pdf", "efface.pdf"} {
		if _, err := os.Stat(filepath.Join(a.DossierPieces(), fam, nom)); err != nil {
			t.Errorf("%s effacé : %v", nom, err)
		}
	}

	// Courriel sans fichier : 404, pas 500.
	c.Actifs["essai"] = true
	a.AjouterJoints("essai", func(context.Context, *Contexte, int64) (bool, bool) { return true, true })
	req := httptest.NewRequest("GET", "/joints/"+strconv.FormatInt(perdu.ID, 10)+"/voir", nil)
	req.SetPathValue("id", strconv.FormatInt(perdu.ID, 10))
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	a.voirJoint(rec, req, c)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("courriel sans fichier : statut %d", rec.Code)
	}
}

// Le ménage de chaque heure oublie les nouvelles de plus de 7 jours, même
// pour une famille qui n'en écrit plus (avant : seulement à la suivante).
func TestMenageJournal(t *testing.T) {
	a, _, _ := familleTest(t)
	ctx := context.Background()
	c := contexteDe(t, a, "marie")
	maintenant := time.Now().Unix()
	for _, le := range []int64{maintenant - 8*24*3600, maintenant - 3600} {
		if err := a.Q.AjouterJournal(ctx, donnees.AjouterJournalParams{FamilleID: c.Famille.ID, Module: "notes", Texte: "essai", Le: le}); err != nil {
			t.Fatal(err)
		}
	}
	a.Menage(ctx)
	var n int
	if err := a.DB.QueryRowContext(ctx, "SELECT count(*) FROM journal WHERE famille_id = ?", c.Famille.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d nouvelles gardées, 1 attendue (la récente)", n)
	}
}
