// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

// abonnementFactice : un abonnement valide (clés réelles, service FCM).
func abonnementFactice(t *testing.T, fin string) string {
	t.Helper()
	cle, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	b, _ := json.Marshal(map[string]any{
		"endpoint": "https://fcm.googleapis.com/fcm/send/" + fin,
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(cle.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(auth),
		},
	})
	return string(b)
}

func TestNotificationsPush(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	// La clé est gardée : un second démarrage relit la même.
	public := a.Push.public
	if err := a.DemarrerPush(ctx); err != nil || a.Push.public != public {
		t.Fatal("clé VAPID recréée au redémarrage")
	}

	var mu sync.Mutex
	var envois []string
	expire := false
	a.Push.envoyer = func(_ context.Context, ab *webpush.Abonnement, corps []byte, o webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		envois = append(envois, ab.Adresse+" "+string(corps))
		if expire {
			return webpush.ErrExpire
		}
		return nil
	}

	// Thomas rejoint la famille et abonne son téléphone.
	marie.get("/famille")
	_, page := marie.post("/famille/invitations", map[string]string{"role": "parent", "mdp": "un grand nid douillet"})
	lien := page[strings.Index(page, "/invitation/"):][:len("/invitation/")+43]
	thomas := nouveauNavigateur(t, srv)
	thomas.post(lien, map[string]string{"prenom": "Thomas", "identifiant": "thomas", "mdp": "le papa du nid", "mdp2": "le papa du nid"})
	thomas.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "thomas")))
	req.Header.Set("X-Jeton", thomas.jeton)
	rep, err := thomas.c.Do(req)
	if err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatalf("abonnement : %v %v", rep.StatusCode, err)
	}
	// Abonnement refusé : service inconnu.
	req, _ = http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(strings.Replace(abonnementFactice(t, "x"), "fcm.googleapis.com", "pirate.example", 1)))
	req.Header.Set("X-Jeton", thomas.jeton)
	if rep, _ := thomas.c.Do(req); rep.StatusCode != http.StatusBadRequest {
		t.Fatalf("service inconnu accepté : %d", rep.StatusCode)
	}

	attendre := func(n int) []string {
		for i := 0; i < 200; i++ {
			mu.Lock()
			l := append([]string(nil), envois...)
			mu.Unlock()
			if len(l) >= n {
				return l
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), envois...)
	}
	cMarie := contexteDe(t, a, "marie")

	// Module « courses » : pas dans les choix par défaut → rien.
	a.Publier(cMarie, "courses", "Marie a ajouté « Pain »")
	// Module « agenda » : envoyé à Thomas (pas à Marie, l'autrice).
	a.Publier(cMarie, "agenda", "Marie a ajouté « Piscine »")
	l := attendre(1)
	time.Sleep(50 * time.Millisecond)
	l = attendre(1)
	if len(l) != 1 || !strings.Contains(l[0], "fcm/send/thomas") || !strings.Contains(l[0], "Piscine") || !strings.Contains(l[0], `"url":"/agenda"`) {
		t.Fatalf("envois : %v", l)
	}
	// Avec un lien : toucher la notification ouvre cette page (pas le module).
	a.PublierLien(cMarie, "agenda", "Marie a ajouté « Judo »", "/agenda?date=2026-12-01", nil)
	if l = attendre(2); len(l) != 2 || !strings.Contains(l[1], `"url":"/agenda?date=2026-12-01"`) {
		t.Fatalf("notification avec un lien : %v", l)
	}

	// Notification pour Marie seulement : rien pour Thomas.
	a.PublierPour(cMarie, "agenda", "Pour Marie seulement", []int64{membreID(t, a, "marie")})
	time.Sleep(100 * time.Millisecond)
	if l := attendre(2); len(l) != 2 {
		t.Fatalf("notification ciblée envoyée à un autre membre : %v", l)
	}

	// Thomas a une page ouverte : pas de push.
	ch := a.Direct.abonner(1, membreID(t, a, "thomas"), nil)
	a.Publier(cMarie, "agenda", "Marie a ajouté « Dentiste »")
	time.Sleep(100 * time.Millisecond)
	if len(attendre(2)) != 2 {
		t.Fatal("push envoyé alors que la page est ouverte")
	}
	// Appel voulu (« Je pars faire les courses ») : envoyé même sans le
	// module Courses choisi, et même page ouverte.
	a.Appeler(cMarie, "courses", "Marie part faire les courses", "/courses/liste/1")
	if l := attendre(3); len(l) != 3 || !strings.Contains(l[2], "fcm/send/thomas") || !strings.Contains(l[2], `"url":"/courses/liste/1"`) {
		t.Fatalf("appel voulu : %v", l)
	}
	a.Direct.desabonner(1, ch)

	// Abonnement expiré : supprimé.
	mu.Lock()
	expire = true
	mu.Unlock()
	a.Publier(cMarie, "taches", "Marie a ajouté une tâche")
	attendre(4)
	for i := 0; i < 100; i++ {
		if n, _ := a.Q.CompterAbonnements(context.Background(), membreID(t, a, "thomas")); n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("abonnement expiré non supprimé")
}

func membreID(t *testing.T, a *App, ident string) int64 {
	t.Helper()
	m, err := a.Q.MembreParIdentifiant(context.Background(), sqlTexte(ident))
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func contexteDe(t *testing.T, a *App, ident string) *Contexte {
	t.Helper()
	m, err := a.Q.MembreParIdentifiant(context.Background(), sqlTexte(ident))
	if err != nil {
		t.Fatal(err)
	}
	f, err := a.Q.FamilleParID(context.Background(), m.FamilleID)
	if err != nil {
		t.Fatal(err)
	}
	return a.NouveauContexte(m, f, "", nil)
}

func sqlTexte(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func TestRappelsDuMatin(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var recus []string
	a.Push.envoyer = func(_ context.Context, _ *webpush.Abonnement, corps []byte, _ webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		recus = append(recus, string(corps))
		return nil
	}
	// Une échéance aujourd'hui, une dans 7 jours, une dans 3 jours (pas de
	// rappel) ; dans 15 jours : une qui demande un rappel ce jour-là, dans 30 :
	// une qui en demande un 15 jours avant (pas aujourd'hui).
	a.AjouterEcheances("courses", func(_ context.Context, f donnees.Famille, debut, fin time.Time) ([]Echeance, error) {
		var out []Echeance
		auj := minuitDe(time.Now().In(lieuFamille(f)))
		for _, n := range []int{0, 3, 7, 15, 30} {
			j := auj.AddDate(0, 0, n)
			if !j.Before(debut) && j.Before(fin) {
				avant := 0
				if n >= 15 {
					avant = 15
				}
				out = append(out, Echeance{Jour: j, Titre: fmt.Sprintf("Échéance J+%d", n), Emoji: "⏰", Module: "courses", Avant: avant})
			}
		}
		return out, nil
	})
	marie.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatal("abonnement")
	}
	// Heure de la famille (Europe/Paris par défaut) : seulement à 9 h.
	paris, _ := time.LoadLocation("Europe/Paris")
	maintenant := time.Now().In(paris)
	a9h := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 9, 0, 0, 0, paris)
	if n := a.envoyerRappelsA(ctx, a9h.Add(-time.Hour), true); n != 0 {
		t.Fatalf("%d rappels à 8 h, aucun attendu", n)
	}
	if n := a.envoyerRappelsA(ctx, a9h.Add(12*time.Hour), true); n != 0 {
		t.Fatalf("%d rappels à 21 h, aucun attendu (trop tard)", n)
	}
	// Serveur arrêté à 9 h, revenu à 10 h : les rappels partent quand même…
	if n := a.envoyerRappelsA(ctx, a9h.Add(time.Hour), true); n != 3 {
		t.Fatalf("%d rappels à 10 h (rattrapage), 3 attendus", n)
	}
	// … mais une seule fois par jour.
	if n := a.envoyerRappelsA(ctx, a9h.Add(2*time.Hour), true); n != 0 {
		t.Fatalf("%d rappels à 11 h, aucun attendu (déjà envoyés)", n)
	}
	for i := 0; i < 200; i++ {
		mu.Lock()
		l := len(recus)
		mu.Unlock()
		if l >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // une éventuelle deuxième notification
	mu.Lock()
	defer mu.Unlock()
	tout := strings.Join(recus, "\n")
	// Une seule notification pour les trois rappels (sinon la seconde
	// remplace la première à l'écran).
	if len(recus) != 1 || !strings.Contains(tout, "Aujourd'hui : Échéance J+0") || !strings.Contains(tout, "Dans 7 jours : Échéance J+7") ||
		!strings.Contains(tout, "Dans 15 jours : Échéance J+15") || strings.Contains(tout, "J+30") || strings.Contains(tout, "J+3\n") {
		t.Fatalf("rappels reçus : %v", recus)
	}
	// Le bloc « À venir » de l'accueil les montre (30 jours).
	if _, page := marie.get("/"); !strings.Contains(page, "À venir") || !strings.Contains(page, "Échéance J&#43;3") {
		t.Fatal("bloc À venir")
	}
}

// Moi › Notifications : seuls les modules qui envoient des notifications
// ont un interrupteur (les autres ne servaient à rien).
func TestChoixNotificationsUtiles(t *testing.T) {
	_, _, marie := familleTest(t)
	_, page := marie.get("/moi")
	if !strings.Contains(page, `name="push_courses"`) || !strings.Contains(page, `name="push_rappels"`) {
		t.Fatal("interrupteurs des modules qui notifient absents")
	}
	if strings.Contains(page, `name="push_budget"`) || strings.Contains(page, `name="push_contacts"`) {
		t.Fatal("interrupteur d'un module qui ne notifie jamais")
	}
}

// Rappels : un seul rappel ouvre sa page ; plusieurs ouvrent l'accueil.
func TestTexteRappels(t *testing.T) {
	e := Echeance{Titre: "Vaccin", URL: "/animaux/3"}
	if texte, url := texteRappels([]Echeance{e}, []string{"💉 Aujourd'hui : Vaccin"}); url != "/animaux/3" || texte != "💉 Aujourd'hui : Vaccin" {
		t.Fatalf("un rappel : %q %q", texte, url)
	}
	if texte, url := texteRappels([]Echeance{e, e}, []string{"a", "b"}); url != "/" || texte != "a\nb" {
		t.Fatalf("deux rappels : %q %q", texte, url)
	}
}

// Beaucoup d'échéances : la notification reste assez courte pour partir.
func TestRappelsTropLongs(t *testing.T) {
	var ech []Echeance
	var lignes []string
	for range 90 {
		ech, lignes = append(ech, Echeance{}), append(lignes, "🧊 Aujourd'hui : "+strings.Repeat("é", 40))
	}
	texte, _ := texteRappels(ech, lignes)
	if strings.Count(texte, "\n") != lignesMatin || !strings.HasSuffix(texte, "… et 78 autres") {
		t.Fatalf("%q", texte)
	}
	for _, x := range []string{texte, strings.Repeat("é", 5000), strings.Repeat("<", 5000), "court"} {
		if n := len(corpsNotification(x, "/", "rappels")); n > 2900 {
			t.Errorf("%d octets", n)
		}
	}
}

// Deux rappels ne se remplacent pas à l'écran ; l'activité d'un module, si.
func TestGroupeNotification(t *testing.T) {
	r := func(texte string) annonce {
		return annonce{famille: 1, module: moduleRappels, origine: "ecole", texte: texte, url: "/ecole", toujours: true}
	}
	a, b := r("Léa, pour demain : maillot").groupe(), r("Tom, pour demain : flûte").groupe()
	if a == b || a != r("Léa, pour demain : maillot").groupe() || len(a) > 32 {
		t.Errorf("%q %q", a, b)
	}
	if g := (annonce{module: "courses", texte: "x"}).groupe(); g != "courses" {
		t.Error(g)
	}
}

// Un rappel à une heure choisie réveille le téléphone ; l'activité et les
// résumés attendent.
func TestRappelUrgent(t *testing.T) {
	for _, x := range []struct {
		nom     string
		an      annonce
		urgente bool
	}{
		{"rappel d'une tâche", annonce{module: "taches", toujours: true}, true},
		{"rappel de l'agenda", annonce{module: moduleRappels, origine: "agenda", toujours: true}, true},
		{"rappels du matin", annonce{module: moduleRappels}, true},
		{"mission d'un enfant", annonce{module: "enfants"}, true},
		{"activité", annonce{module: "taches"}, false},
		{"je pars faire les courses", annonce{module: "courses", toujours: true, voulu: true}, false},
		{"résumé de la semaine", annonce{module: moduleSemaine, toujours: true}, false},
		{"résumé du soir", annonce{module: moduleSoir, toujours: true}, false},
	} {
		if x.an.urgente() != x.urgente {
			t.Errorf("%s : urgente = %v", x.nom, !x.urgente)
		}
	}
}

// Le journal dit pourquoi un rappel n'arrive à personne : aucun téléphone,
// ou « Tâches » décoché. Coché : il part, en urgence.
func TestRappelRecuParPersonne(t *testing.T) {
	a, _, marie := familleTest(t)
	var journal bytes.Buffer
	a.Journal = slog.New(slog.NewTextHandler(&journal, nil))
	var urgents []bool
	p := &Pousseur{a: a, envoyer: func(_ context.Context, _ *webpush.Abonnement, _ []byte, o webpush.Options) error {
		urgents = append(urgents, o.Urgent)
		return nil
	}}
	famille := contexteDe(t, a, "marie").Famille.ID
	rappel := annonce{famille: famille, module: "taches", texte: "⏰ Poubelles", toujours: true}
	p.diffuser(t.Context(), rappel)
	if s := journal.String(); !strings.Contains(s, "rappel reçu par personne") || !strings.Contains(s, "appareils_decoches=0") || strings.Contains(s, "Poubelles") {
		t.Fatalf("sans téléphone : %s", s)
	}
	marie.get("/moi")
	req, _ := http.NewRequest("POST", marie.srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "marie")))
	req.Header.Set("X-Jeton", marie.jeton)
	if rep, err := marie.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatal("abonnement")
	}
	marie.post("/moi/notifications", map[string]string{"push_rappels": "1"})
	journal.Reset()
	p.diffuser(t.Context(), rappel)
	if s := journal.String(); !strings.Contains(s, "appareils_decoches=1") || len(urgents) != 0 {
		t.Fatalf("« Tâches » décoché : %s", s)
	}
	marie.post("/moi/notifications", map[string]string{"push_taches": "1"})
	journal.Reset()
	p.diffuser(t.Context(), rappel)
	if len(urgents) != 1 || !urgents[0] || strings.Contains(journal.String(), "par personne") {
		t.Fatalf("« Tâches » coché : %v %s", urgents, journal.String())
	}
}

// Modules désactivés un temps : leurs réglages (notifications, ordre de
// l'accueil) reviennent avec eux.
func TestReglagesModuleDesactive(t *testing.T) {
	a, _, marie := familleTest(t)
	for _, sql := range []string{"UPDATE familles SET modules = 'agenda,courses'", "UPDATE membres SET push_modules = 'agenda,sondages', accueil = '-courses,agenda,-sondages'"} {
		if _, err := a.DB.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	marie.get("/moi")
	marie.post("/moi/notifications", map[string]string{"push_courses": "1"})
	marie.post("/moi/accueil", map[string]string{"ordre": "agenda,courses", "affiche_agenda": "1"})
	var push, accueil string
	if err := a.DB.QueryRow("SELECT push_modules, accueil FROM membres WHERE id = 1").Scan(&push, &accueil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(push, "sondages") || strings.Contains(push, "agenda") || accueil != "agenda,-courses,-sondages" {
		t.Errorf("%q %q", push, accueil)
	}
}

// Photos impossibles à copier : la sauvegarde n'est pas annoncée bonne.
func TestSauvegardePhotosRatee(t *testing.T) {
	a, _, _ := familleTest(t)
	photo := filepath.Join(a.DossierPieces(), "1", "x.jpg")
	dossier := filepath.Join(a.Config.Donnees, "sauvegardes")
	_ = os.MkdirAll(filepath.Dir(photo), 0o750)
	_ = os.MkdirAll(dossier, 0o750)
	for _, f := range []string{photo, filepath.Join(dossier, "pieces")} { // un fichier à la place du dossier
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.sauvegarder(t.Context(), dossier)
	etat, _ := a.Q.LireServeur(t.Context(), "sauvegarde")
	if !strings.Contains(string(etat), "photos") || strings.Contains(string(etat), `"ok":true`) {
		t.Errorf("état : %s", etat)
	}
	if x, _ := a.Q.LireServeur(t.Context(), cleAlerte); len(x) == 0 {
		t.Error("parents pas prévenus")
	}
}

// Temps réel : le texte d'une notification ciblée ne s'affiche que chez les
// membres visés ; les autres pages se mettent quand même à jour.
func TestDirectCible(t *testing.T) {
	d := nouveauDirect()
	vise, autre := d.abonner(1, 10, nil), d.abonner(1, 20, nil)
	d.PublierPour(1, Message{Module: "enfants", Texte: "à valider"}, []int64{10})
	if m := string(<-vise); !strings.Contains(m, "à valider") {
		t.Fatalf("membre visé : %s", m)
	}
	if m := string(<-autre); strings.Contains(m, "à valider") || !strings.Contains(m, `"module":"enfants"`) {
		t.Fatalf("autre membre : %s", m)
	}
}

// Carte « Serveur » : la dernière sauvegarde (réussie ou non) est montrée
// aux parents d'un serveur d'une seule famille, et à la supervision.
func TestCarteServeur(t *testing.T) {
	a, srv, marie := familleTest(t)
	if _, page := marie.get("/famille"); !strings.Contains(page, "🖥️ Serveur") || !strings.Contains(page, "pas encore") {
		t.Fatal("carte Serveur absente")
	}
	a.noterSauvegarde(context.Background(), EtatSauvegarde{Le: time.Now().Unix(), Erreur: "la sauvegarde a échoué"})
	if _, page := marie.get("/famille"); !strings.Contains(page, "❌") || !strings.Contains(page, "la sauvegarde a échoué") {
		t.Fatal("échec de la sauvegarde non montré")
	}
	rep, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	var s Sante
	_ = json.NewDecoder(rep.Body).Decode(&s)
	if s.Sauvegarde == "" || s.SauvegardeOK == nil || *s.SauvegardeOK {
		t.Fatalf("/health : %+v", s)
	}
	if Octets(2516582) != "2,4 Mo" || Octets(2048) != "2 Ko" {
		t.Fatal(Octets(2516582))
	}
}

// Échéance privée (abonnement ou projet privé) : seul son propriétaire la
// voit et la reçoit, dans sa propre notification du matin ; l'autre parent
// reçoit la notification commune, sans elle.
func TestRappelsPrives(t *testing.T) {
	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	recus := map[string][]string{}
	a.Push.envoyer = func(_ context.Context, ab *webpush.Abonnement, corps []byte, _ webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		qui := ab.Adresse[strings.LastIndex(ab.Adresse, "/")+1:]
		recus[qui] = append(recus[qui], string(corps))
		return nil
	}
	a.AjouterEcheances("courses", func(_ context.Context, f donnees.Famille, debut, fin time.Time) ([]Echeance, error) {
		auj := minuitDe(time.Now().In(lieuFamille(f)))
		if auj.Before(debut) || !auj.Before(fin) {
			return nil, nil
		}
		return []Echeance{{Jour: auj, Titre: "Pour tous", Emoji: "⏰", Module: "courses"},
			{Jour: auj, Titre: "Secret de Marie", Emoji: "🔒", Module: "courses", Pour: 1}}, nil
	})
	abonner := func(n *navigateur, nom string) {
		n.get("/moi")
		req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, nom)))
		req.Header.Set("X-Jeton", n.jeton)
		if rep, err := n.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
			t.Fatal("abonnement")
		}
	}
	marie.get("/famille")
	_, page := marie.post("/famille/invitations", map[string]string{"role": "parent", "mdp": "un grand nid douillet"})
	lien := page[strings.Index(page, "/invitation/"):][:len("/invitation/")+43]
	paul := nouveauNavigateur(t, srv)
	paul.post(lien, map[string]string{"prenom": "Paul", "identifiant": "paul", "mdp": "le papa du nid", "mdp2": "le papa du nid"})
	abonner(marie, "marie")
	abonner(paul, "paul")
	paris, _ := time.LoadLocation("Europe/Paris")
	maintenant := time.Now().In(paris)
	a9h := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 9, 30, 0, 0, paris)
	a.envoyerRappelsA(ctx, a9h, true)
	for i := 0; i < 200; i++ {
		mu.Lock()
		n := len(recus["marie"]) + len(recus["paul"])
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(recus["marie"]) != 1 || !strings.Contains(recus["marie"][0], "Secret de Marie") || !strings.Contains(recus["marie"][0], "Pour tous") {
		t.Fatalf("Marie : %v", recus["marie"])
	}
	if len(recus["paul"]) != 1 || strings.Contains(recus["paul"][0], "Secret") || !strings.Contains(recus["paul"][0], "Pour tous") {
		t.Fatalf("Paul : %v", recus["paul"])
	}
	// « À venir » sur l'accueil : pareil.
	if _, p := paul.get("/"); strings.Contains(p, "Secret de Marie") {
		t.Fatal("échéance privée sur l'accueil de Paul")
	}
	if _, p := marie.get("/"); !strings.Contains(p, "Secret de Marie") {
		t.Fatal("échéance privée absente de l'accueil de Marie")
	}
}

// Heures calmes : la plage (y compris celle qui passe minuit), et à l'envoi :
// pas d'activité pendant celles du membre, mais un rappel à heure dite oui.
func TestHeuresCalmes(t *testing.T) {
	h := func(s string) time.Time { x, _ := time.Parse("15:04", s); return x }
	for _, c := range []struct {
		de, a, t string
		calme    bool
	}{
		{"21:00", "07:00", "23:30", true}, {"21:00", "07:00", "06:59", true}, {"21:00", "07:00", "07:00", false},
		{"21:00", "07:00", "12:00", false}, {"13:00", "14:00", "13:30", true}, {"13:00", "14:00", "14:00", false},
		{"", "", "23:00", false}, {"21:00", "21:00", "21:00", false}, {"xx", "07:00", "01:00", false},
	} {
		if got := EnHeuresCalmes(c.de, c.a, h(c.t)); got != c.calme {
			t.Errorf("%s–%s à %s : %v, attendu %v", c.de, c.a, c.t, got, c.calme)
		}
	}

	a, srv, marie := familleTest(t)
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	if err := a.DemarrerPush(ctx); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var envois []string
	a.Push.envoyer = func(_ context.Context, ab *webpush.Abonnement, corps []byte, o webpush.Options) error {
		mu.Lock()
		defer mu.Unlock()
		envois = append(envois, string(corps))
		return nil
	}
	marie.get("/famille")
	_, page := marie.post("/famille/invitations", map[string]string{"role": "parent", "mdp": "un grand nid douillet"})
	lien := page[strings.Index(page, "/invitation/"):][:len("/invitation/")+43]
	thomas := nouveauNavigateur(t, srv)
	thomas.post(lien, map[string]string{"prenom": "Thomas", "identifiant": "thomas", "mdp": "le papa du nid", "mdp2": "le papa du nid"})
	thomas.get("/moi")
	req, _ := http.NewRequest("POST", srv.URL+"/push/abonnement", strings.NewReader(abonnementFactice(t, "thomas")))
	req.Header.Set("X-Jeton", thomas.jeton)
	if rep, err := thomas.c.Do(req); err != nil || rep.StatusCode != http.StatusNoContent {
		t.Fatal("abonnement")
	}
	// Plage invalide refusée ; plage autour de maintenant (heure de Paris).
	// Une seule des deux heures : refusé, pas « retirées » en gardant l'autre.
	if code, _ := thomas.post("/moi/calme", map[string]string{"actives": "1", "de": "", "a": "07:00"}); code != http.StatusBadRequest {
		t.Errorf("une seule heure : %d", code)
	}
	if code, _ := thomas.post("/moi/calme", map[string]string{"actives": "1", "de": "22:00", "a": "22:00"}); code != http.StatusBadRequest {
		t.Fatalf("plage vide acceptée : %d", code)
	}
	paris, _ := time.LoadLocation("Europe/Paris")
	now := time.Now().In(paris)
	de, jusqua := now.Add(-time.Hour).Format("15:04"), now.Add(time.Hour).Format("15:04")
	if code, _ := thomas.post("/moi/calme", map[string]string{"actives": "1", "de": de, "a": jusqua}); code != 200 {
		t.Fatalf("heures calmes : %d", code)
	}
	if _, p := thomas.get("/moi"); !strings.Contains(p, "🌙 "+de+"–"+jusqua) {
		t.Fatal("heures calmes non montrées")
	}
	cMarie := contexteDe(t, a, "marie")
	famille := cMarie.Famille.ID
	a.Publier(cMarie, "agenda", "Marie a ajouté « Piscine »")                           // activité : rien
	a.Rappeler(ctx, famille, "agenda", "Dentiste dans 1 h", "/agenda", nil, Validite{}) // rappel : oui
	for i := 0; i < 200; i++ {
		mu.Lock()
		n := len(envois)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(envois) != 1 || !strings.Contains(envois[0], "Dentiste") {
		t.Fatalf("pendant les heures calmes : %v", envois)
	}
}

// L'heure des rappels choisie par la famille est suivie ; une heure hors de
// la liste est refusée ; un ancien formulaire (sans l'heure) ne la change pas.
func TestHeureDesRappels(t *testing.T) {
	a, _, marie := familleTest(t)
	marie.get("/famille")
	reglages := func(h string) int {
		v := map[string]string{"nom": "Martin", "fuseau": "Europe/Paris", "devise": "EUR"}
		if h != "" {
			v["rappels"] = h
		}
		code, _ := marie.post("/famille/reglages", v)
		return code
	}
	for _, h := range []string{"5", "19", "x"} {
		if code := reglages(h); code != http.StatusBadRequest {
			t.Errorf("%s : %d", h, code)
		}
	}
	reglages("7")
	reglages("")
	f, err := a.Q.FamilleParID(context.Background(), 1)
	if err != nil || f.HeureRappels != 7 {
		t.Fatalf("heure : %d %v", f.HeureRappels, err)
	}
	if _, p := marie.get("/famille"); !strings.Contains(p, `<option value="7" selected>7 h</option>`) {
		t.Error("choix montré")
	}
	for h, veut := range map[int]bool{6: false, 7: true, 19: true, 20: false} {
		if heureDeRappel(f, h) != veut {
			t.Errorf("%d h", h)
		}
	}
}
