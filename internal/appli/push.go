// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"familycocon/internal/donnees"
	"familycocon/internal/webpush"
)

// Notifications Web Push : quand un membre fait quelque chose (ajoute un
// événement, valide une mission…), les autres membres qui n'ont pas
// l'application ouverte reçoivent une notification sur leur téléphone.
//   - la clé VAPID du serveur est créée au premier démarrage et gardée en
//     base (elle suit les sauvegardes) ;
//   - les envois partent d'une file en arrière-plan : une requête n'attend
//     jamais Google, Apple ou Mozilla ;
//   - un abonnement que le service dit expiré est supprimé.

// Pousseur : la file d'envoi des notifications.
type Pousseur struct {
	a        *App
	cle      *ecdsa.PrivateKey
	public   string
	file     chan annonce
	client   *http.Client
	envoyer  func(ctx context.Context, ab *webpush.Abonnement, corps []byte, o webpush.Options) error
	attentes []time.Duration // rappel non parti : attente avant chaque nouvel essai
}

// Validite : jusqu'à quand un rappel dit vrai (« Dans 15 min », « Demain »).
// Zéro : 12 heures, sans vérifier.
type Validite struct {
	Jusqua time.Time // après, il n'est plus montré : ni gardé par Google ou Apple (téléphone éteint), ni réessayé
	// Texte : relu avant un nouvel essai ; vide : plus la peine (tâche cochée,
	// médicament donné entre-temps).
	Texte func(context.Context) string
}

// FinDeJour : pour un texte qui dit « Aujourd'hui » ou « Demain ».
func FinDeJour(t time.Time) Validite { return Validite{Jusqua: minuitDe(t).AddDate(0, 0, 1)} }

// dureePush : le temps qu'un service de push garde un message.
const dureePush = 12 * time.Hour

// reste : combien de temps garder le message ; faux : trop tard.
func (v Validite) reste() (time.Duration, bool) {
	if v.Jusqua.IsZero() {
		return dureePush, true
	}
	d := time.Until(v.Jusqua)
	return min(d, dureePush), d >= time.Second
}

type annonce struct {
	famille, auteur int64
	module, texte   string
	parents         bool    // aux parents seulement
	sansParents     bool    // à tous sauf les parents (rappels : les parents ont leur propre texte)
	url             string  // page ouverte au toucher (sinon celle du module)
	pour            []int64 // membres visés (vide : toute la famille)
	sauf            []int64 // membres exclus (ils ont reçu leur propre version)
	toujours        bool    // même aux membres qui ont l'appli ouverte (rappel à une heure dite)
	voulu           bool    // même aux membres qui n'ont pas choisi ce module (appel voulu, voir Appeler)
	valide          Validite
	origine         string // module d'où vient un rappel (agenda) : pas envoyé à un enfant à qui il est caché
}

// tailleFile : au-delà, les annonces sont perdues (elles restent visibles
// dans l'application) : pas de mémoire qui gonfle si un service est lent.
const tailleFile = 64

// DemarrerPush charge (ou crée) la clé VAPID et lance la file d'envoi.
func (a *App) DemarrerPush(ctx context.Context) error {
	cle, err := a.cleVAPID(ctx)
	if err != nil {
		return err
	}
	public, err := webpush.ClePublique(cle)
	if err != nil {
		return err
	}
	p := &Pousseur{a: a, cle: cle, public: public, file: make(chan annonce, tailleFile),
		client:   webpush.ClientSur(15 * time.Second),
		attentes: []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}}
	p.envoyer = func(ctx context.Context, ab *webpush.Abonnement, corps []byte, o webpush.Options) error {
		return webpush.Envoyer(ctx, p.client, ab, corps, o)
	}
	a.Push = p
	go p.boucle(ctx)
	return nil
}

func (a *App) cleVAPID(ctx context.Context) (*ecdsa.PrivateKey, error) {
	brut, err := a.Q.LireServeur(ctx, "vapid")
	if errors.Is(err, sql.ErrNoRows) {
		cle, err := webpush.NouvelleCle()
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalECPrivateKey(cle)
		if err != nil {
			return nil, err
		}
		if err := a.Q.EcrireServeur(ctx, donnees.EcrireServeurParams{Nom: "vapid", Valeur: der}); err != nil {
			return nil, err
		}
		// Relue : si deux démarrages se croisent, tout le monde garde la même.
		if brut, err = a.Q.LireServeur(ctx, "vapid"); err != nil {
			return nil, err
		}
		a.Journal.Info("clé de notification (VAPID) créée")
	} else if err != nil {
		return nil, err
	}
	return x509.ParseECPrivateKey(brut)
}

// RappelsCoupes : pourquoi ce membre ne recevra pas les rappels du module
// (phrase à montrer là où il choisit l'heure ; vide : il les recevra).
func (a *App) RappelsCoupes(ctx context.Context, c *Contexte, module string) string {
	if n, err := a.Q.CompterAbonnements(ctx, c.Membre.ID); err != nil {
		return "" // pas de quoi empêcher d'ouvrir la page
	} else if n == 0 {
		return "Notifications non activées : vous ne recevrez pas ce rappel."
	}
	m, ok := ModuleParCle(module)
	if module == moduleRappels {
		m.Nom, ok = "Rappels", true
	}
	if ok && !contient(strings.Split(c.Membre.PushModules, ","), module) {
		return "Notifications « " + m.Nom + " » décochées : vous ne recevrez pas ce rappel."
	}
	return ""
}

// Annoncer met une notification dans la file (sans attendre).
func (p *Pousseur) Annoncer(famille, auteur int64, module, texte string) {
	p.annoncer(annonce{famille: famille, auteur: auteur, module: module, texte: texte})
}

func (p *Pousseur) annoncer(an annonce) {
	select {
	case p.file <- an:
	default:
		p.a.Journal.Warn("file des notifications pleine : notification perdue")
	}
}

// AnnoncerParents : comme Annoncer, pour les parents seulement.
func (p *Pousseur) AnnoncerParents(famille int64, module, texte string) {
	select {
	case p.file <- annonce{famille: famille, module: module, texte: texte, parents: true}:
	default:
		p.a.Journal.Warn("file des notifications pleine : notification perdue")
	}
}

func (p *Pousseur) boucle(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case an := <-p.file:
			func() {
				defer p.a.rattraper("notifications")
				p.diffuser(ctx, an)
			}()
		}
	}
}

// groupe : une notification remplace celle du même groupe, à l'écran et chez
// le service de push si le téléphone est éteint. Bien pour l'activité d'un
// module (la dernière suffit), pas pour des rappels : chacun a le sien (32
// signes au plus, lettres et chiffres : limite de l'en-tête Topic).
func (an annonce) groupe() string {
	if !an.toujours || an.voulu || an.resume() {
		return an.module
	}
	h := sha256.Sum256([]byte(an.module + "|" + an.origine + "|" + an.url + "|" + an.texte))
	return "r" + hex.EncodeToString(h[:12])
}

// aHeureDite : un rappel à une heure choisie ou celui du matin, pas de
// l'activité ni un résumé (la semaine, le soir).
func (an annonce) aHeureDite() bool {
	return an.module == moduleRappels ||
		(an.toujours && !an.voulu && !an.resume())
}

// resume : le résumé de la semaine ou du soir.
func (an annonce) resume() bool { return an.module == moduleSemaine || an.module == moduleSoir }

// urgente : à montrer tout de suite, même si le téléphone est en veille.
// Sinon Android peut attendre qu'on le rallume : un rappel de 18 h arriverait
// à 20 h. L'activité et les résumés peuvent attendre (batterie).
func (an annonce) urgente() bool { return an.module == "enfants" || an.aHeureDite() }

// corpsNotification : ce que lit le téléphone. Un texte trop long est coupé :
// au-delà de 3000 octets, rien ne partirait (voir internal/webpush).
func corpsNotification(texte, url, groupe string) []byte {
	var corps []byte
	for _, limite := range []int{2000, 400} {
		if len(texte) > limite {
			n := limite
			for !utf8.RuneStart(texte[n]) {
				n--
			}
			texte = texte[:n] + "…"
		}
		corps, _ = json.Marshal(map[string]string{"titre": "FamilyCocon", "texte": texte, "url": url, "groupe": groupe})
		if len(corps) <= 2900 {
			break
		}
	}
	return corps
}

// diffuser envoie l'annonce aux appareils de la famille concernés.
func (p *Pousseur) diffuser(ctx context.Context, an annonce) {
	abos, err := p.a.Q.AbonnementsFamille(ctx, donnees.AbonnementsFamilleParams{FamilleID: an.famille, Auteur: an.auteur})
	if err != nil {
		p.a.Journal.Error("notifications : lecture des abonnements", "erreur", err)
		return
	}
	url := "/"
	if m, ok := ModuleParCle(an.module); ok {
		url = m.URL
		an.parents = an.parents || m.Parents
	}
	if an.url != "" {
		url = an.url
	}
	groupeNotif := an.groupe()
	corps := corpsNotification(an.texte, url, groupeNotif)
	// Heures calmes : une notification d'activité n'est pas envoyée pendant
	// celles du membre (elle reste visible dans l'appli). Les rappels à une
	// heure choisie et celui du matin partent quand même.
	// « Je pars faire les courses » (appel voulu) est de l'activité : il se
	// tait aussi. Les résumés de la semaine et du soir (rien
	// d'urgent) aussi.
	calme := p.calme(ctx, an)
	// Quelques envois à la fois : un service de push lent (20 s de délai)
	// ne retarde pas les autres appareils ni les annonces suivantes.
	var groupe sync.WaitGroup
	places := make(chan struct{}, envoisSimultanes)
	nonChoisi, envoyes := 0, 0 // appareils (pour le journal)
	options := webpush.Options{Cle: p.cle, Sujet: p.a.Config.ContactPush, Groupe: groupeNotif, Urgent: an.urgente()}
	// Le premier envoi suit l'heure prévue : une minute au moins.
	duree, _ := an.valide.reste()
	options.Duree = max(duree, time.Minute)
	var verrou sync.Mutex
	var rates []int64 // abonnements à qui renvoyer plus tard
	for _, ab := range abos {
		// Un rappel du matin ne s'affiche nulle part ailleurs : il part même si
		// le membre a une page ouverte (un onglet oublié sur l'ordinateur).
		enLigne := an.module != moduleRappels && !an.toujours && p.a.Direct.EnLigne(an.famille, ab.MembreID)
		choisi := an.voulu || contient(strings.Split(ab.PushModules, ","), an.module)
		if enLigne ||
			(an.parents && ab.Role != RoleParent) || (an.sansParents && ab.Role == RoleParent) ||
			(ab.Role != RoleParent && cache(ab.ModulesCaches, an.module, an.origine)) || // module caché à cet enfant
			(len(an.pour) > 0 && !slices.Contains(an.pour, ab.MembreID)) || slices.Contains(an.sauf, ab.MembreID) ||
			calme(ab.CalmeDebut, ab.CalmeFin) {
			continue
		}
		if !choisi {
			nonChoisi++
			continue
		}
		envoyes++
		places <- struct{}{}
		groupe.Add(1)
		go func() {
			defer groupe.Done()
			defer func() { <-places }()
			defer p.a.rattraper("envoi d'une notification")
			if p.remettre(ctx, ab, corps, options) {
				verrou.Lock()
				rates = append(rates, ab.ID)
				verrou.Unlock()
			}
		}()
	}
	groupe.Wait()
	// Un rappel (ou un résumé) est déjà noté « envoyé » : il ne repartirait jamais (box pas
	// encore rallumée après une coupure, service de push en panne). L'activité,
	// elle, reste visible dans l'appli.
	if (an.aHeureDite() || an.resume()) && len(rates) > 0 {
		go p.reessayer(ctx, an, rates, corps, options)
	}
	// Un rappel que personne ne reçoit : écrit au journal, avec la raison.
	if an.aHeureDite() && envoyes == 0 {
		p.a.Journal.Info("rappel reçu par personne : aucun appareil abonné chez les membres visés, ou notification décochée (Moi › Notifications)",
			"module", an.module, "famille", an.famille, "appareils_decoches", nonChoisi)
	}
}

// remettre : un envoi à un appareil. Vrai : à renvoyer plus tard.
func (p *Pousseur) remettre(ctx context.Context, ab donnees.AbonnementsFamilleRow, corps []byte, o webpush.Options) bool {
	envoi, annuler := context.WithTimeout(ctx, 20*time.Second)
	defer annuler()
	err := p.envoyer(envoi, &webpush.Abonnement{Adresse: ab.Adresse, P256dh: ab.P256dh, Auth: ab.Auth}, corps, o)
	switch {
	case err == nil:
		p.a.compteurs.pushOK.Add(1)
		return false
	case errors.Is(err, webpush.ErrExpire), errors.Is(err, webpush.ErrAbonnement):
		_ = p.a.Q.SupprimerAbonnement(ctx, ab.ID)
		p.a.Journal.Info("abonnement push expiré, supprimé", "membre", ab.MembreID)
		return false
	}
	p.a.compteurs.pushRate.Add(1)
	p.a.Journal.Warn("notification non envoyée", "membre", ab.MembreID, "erreur", err)
	return !errors.Is(err, webpush.ErrRefuse)
}

// calme : ce membre est-il en ce moment dans ses heures calmes ? Toujours non
// pour un rappel à une heure dite.
func (p *Pousseur) calme(ctx context.Context, an annonce) func(debut, fin string) bool {
	var heure time.Time // heure de la famille, lue au premier besoin
	return func(debut, fin string) bool {
		if an.aHeureDite() || debut == "" || fin == "" {
			return false
		}
		if heure.IsZero() {
			heure = time.Now()
			if f, err := p.a.Q.FamilleParID(ctx, an.famille); err == nil {
				if l, err := time.LoadLocation(f.Fuseau); err == nil {
					heure = heure.In(l)
				}
			}
		}
		return EnHeuresCalmes(debut, fin, heure)
	}
}

// reessayer : un rappel (ou un résumé) que des appareils n'ont pas reçu, renvoyé quelques
// fois (1, 5 puis 15 minutes plus tard), un appareil après l'autre. Les
// abonnements sont relus : un appareil déconnecté entre-temps ne reçoit rien.
func (p *Pousseur) reessayer(ctx context.Context, an annonce, rates []int64, corps []byte, o webpush.Options) {
	defer p.a.rattraper("nouvel essai d'une notification")
	for _, attente := range p.attentes {
		select {
		case <-ctx.Done():
			return
		case <-time.After(attente):
		}
		var ok bool
		if o.Duree, ok = an.valide.reste(); ok && an.valide.Texte != nil {
			texte := an.valide.Texte(ctx)
			corps, ok = corpsNotification(texte, an.url, o.Groupe), texte != ""
		}
		if !ok {
			p.a.Journal.Info("rappel pas arrivé à temps, ou plus la peine : abandonné", "module", an.module, "famille", an.famille)
			return
		}
		abos, err := p.a.Q.AbonnementsFamille(ctx, donnees.AbonnementsFamilleParams{FamilleID: an.famille, Auteur: an.auteur})
		if err != nil {
			p.a.Journal.Error("notifications : lecture des abonnements", "erreur", err)
			continue
		}
		calme := p.calme(ctx, an)
		var encore []int64
		for _, ab := range abos {
			// Les heures calmes ont pu commencer depuis (résumés seulement).
			if slices.Contains(rates, ab.ID) && !calme(ab.CalmeDebut, ab.CalmeFin) && p.remettre(ctx, ab, corps, o) {
				encore = append(encore, ab.ID)
			}
		}
		if rates = encore; len(rates) == 0 {
			return
		}
	}
	p.a.Journal.Error("rappel jamais arrivé, même après plusieurs essais", "module", an.module, "famille", an.famille, "appareils", len(rates))
}

// EnHeuresCalmes : t (heure de la famille) est-il dans la plage « debut »
// – « fin » (« 21:00 » – « 07:00 » : elle passe minuit) ? Plage vide ou
// invalide : non.
func EnHeuresCalmes(debut, fin string, t time.Time) bool {
	d, errD := time.Parse("15:04", debut)
	f, errF := time.Parse("15:04", fin)
	if errD != nil || errF != nil {
		return false
	}
	md, mf, m := d.Hour()*60+d.Minute(), f.Hour()*60+f.Minute(), t.Hour()*60+t.Minute()
	switch {
	case md == mf:
		return false
	case md < mf:
		return m >= md && m < mf
	}
	return m >= md || m < mf // la nuit : de 21:00 à minuit, puis jusqu'à 07:00
}

// heuresCalmes : POST /moi/calme (« de », « a » : HH:MM ; vides : aucune).
func (a *App) heuresCalmes(w http.ResponseWriter, r *http.Request, c *Contexte) {
	de, jusqua := r.PostFormValue("de"), r.PostFormValue("a")
	if r.PostFormValue("actives") != "1" {
		de, jusqua = "", ""
	}
	_, errD := time.Parse("15:04", de)
	_, errA := time.Parse("15:04", jusqua)
	if (de != "" || jusqua != "") && (errD != nil || errA != nil || de == jusqua) {
		a.Echec(w, r, http.StatusBadRequest, "Heures calmes : deux heures différentes (par exemple de 21:00 à 07:00).")
		return
	}
	if err := a.Q.ModifierHeuresCalmes(r.Context(), donnees.ModifierHeuresCalmesParams{CalmeDebut: de, CalmeFin: jusqua,
		ID: c.Membre.ID, FamilleID: c.Famille.ID}); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	if de == "" {
		a.Flash(w, "Heures calmes retirées")
	} else {
		a.Flash(w, "Heures calmes : de "+de+" à "+jusqua+" ✓")
	}
	a.Rediriger(w, r, "/moi")
}

// cache : le module de l'annonce (ou celui d'où vient le rappel) est-il
// dans la liste des modules cachés à un enfant ?
func cache(caches, module, origine string) bool {
	l := strings.Split(caches, ",")
	return contient(l, module) || (origine != "" && contient(l, origine))
}

// RappelerDepuis : comme Rappeler, pour une notification « Rappels » qui
// vient d'un module (origine) : un enfant à qui ce module est caché ne la
// reçoit pas (l'agenda caché ne doit pas se montrer par ses rappels).
func (a *App) RappelerDepuis(ctx context.Context, famille int64, module, origine, texte, url string, pour []int64, v Validite) {
	if a.Push == nil {
		return
	}
	a.Push.annoncerEnAttendant(ctx, annonce{famille: famille, module: module, origine: origine, texte: texte, url: url, pour: pour, toujours: true, valide: v})
}

// Rappeler : une notification à l'heure demandée (rappel d'une liste…),
// envoyée même aux membres qui ont l'appli ouverte. pour : membres visés
// (vide : toute la famille). Tâches de fond seulement (attend une place).
func (a *App) Rappeler(ctx context.Context, famille int64, module, texte, url string, pour []int64, v Validite) {
	if a.Push == nil {
		return
	}
	a.Push.annoncerEnAttendant(ctx, annonce{famille: famille, module: module, texte: texte, url: url, pour: pour, toujours: true, valide: v})
}

// RappelerSauf : comme RappelerDepuis, à toute la famille sauf ces membres
// (ils ont reçu leur propre version : « 🚗 C'est toi qui emmènes »).
func (a *App) RappelerSauf(ctx context.Context, famille int64, module, origine, texte, url string, sauf []int64, v Validite) {
	if a.Push == nil {
		return
	}
	a.Push.annoncerEnAttendant(ctx, annonce{famille: famille, module: module, origine: origine, texte: texte, url: url, sauf: sauf, toujours: true, valide: v})
}

// envoisSimultanes : envois vers les services de push en même temps.
const envoisSimultanes = 4

// annoncerEnAttendant : comme Annoncer, mais attend une place dans la file
// (tâches de fond seulement : les rappels du matin de nombreuses familles
// ne doivent pas être perdus parce que la file est pleine).
func (p *Pousseur) annoncerEnAttendant(ctx context.Context, an annonce) {
	select {
	case p.file <- an:
	case <-ctx.Done():
	}
}

// Routes : clé publique, abonnement et désabonnement de l'appareil.
func (a *App) routesPush() {
	a.Route("GET /push/cle", "", Membre, func(w http.ResponseWriter, r *http.Request, c *Contexte) {
		if a.Push == nil {
			http.Error(w, "notifications indisponibles", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(a.Push.public))
	})
	a.Route("POST /push/abonnement", "", Membre, a.abonnerPush)
	a.Route("POST /push/desabonnement", "", Membre, a.desabonnerPush)
	a.Route("POST /moi/notifications", "", Membre, a.choixNotifications)
	a.Route("POST /moi/calme", "", Membre, a.heuresCalmes)
}

// abonnementJS : l'abonnement tel que l'envoie le navigateur (PushSubscription.toJSON).
type abonnementJS struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (a *App) abonnerPush(w http.ResponseWriter, r *http.Request, c *Contexte) {
	var js abonnementJS
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&js); err != nil {
		http.Error(w, "abonnement illisible", http.StatusBadRequest)
		return
	}
	p256, err1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(js.Keys.P256dh, "="))
	auth, err2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(js.Keys.Auth, "="))
	ab := webpush.Abonnement{Adresse: js.Endpoint, P256dh: p256, Auth: auth}
	if err1 != nil || err2 != nil || ab.Valider() != nil {
		http.Error(w, "abonnement refusé", http.StatusBadRequest)
		return
	}
	if err := a.Q.Abonner(r.Context(), donnees.AbonnerParams{MembreID: c.Membre.ID, Adresse: ab.Adresse, P256dh: p256, Auth: auth, CreeLe: time.Now().Unix()}); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	// 10 appareils au plus par membre : les plus anciens sont oubliés
	// (des milliers d'adresses ralentiraient les envois de tout le monde).
	if err := a.Q.GarderDerniersAbonnements(r.Context(), donnees.GarderDerniersAbonnementsParams{Membre: c.Membre.ID, Garder: 10}); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Journal.Info("appareil abonné aux notifications", "membre", c.Membre.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) desabonnerPush(w http.ResponseWriter, r *http.Request, c *Contexte) {
	var js abonnementJS
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&js); err != nil {
		http.Error(w, "illisible", http.StatusBadRequest)
		return
	}
	if err := a.Q.Desabonner(r.Context(), donnees.DesabonnerParams{Adresse: js.Endpoint, MembreID: c.Membre.ID}); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// choixNotifications : modules qui notifient ce membre.
func (a *App) choixNotifications(w http.ResponseWriter, r *http.Request, c *Contexte) {
	if err := r.ParseForm(); err != nil {
		a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
		return
	}
	var choix []string
	montres := map[string]bool{}
	for _, m := range ModulesVisibles(c) {
		montres[m.Cle] = true
	}
	for _, cle := range notificationsAPart {
		if r.PostForm.Get("push_"+cle) == "1" {
			choix = append(choix, cle)
		}
	}
	avant := strings.Split(c.Membre.PushModules, ",")
	for _, m := range Catalogue {
		// Module désactivé en ce moment : pas dans le formulaire, l'ancien
		// choix reste (il compte de nouveau si le module revient).
		if r.PostForm.Get("push_"+m.Cle) == "1" || (!montres[m.Cle] && contient(avant, m.Cle)) {
			choix = append(choix, m.Cle)
		}
	}
	if err := a.Q.ModifierPushModules(r.Context(), donnees.ModifierPushModulesParams{PushModules: strings.Join(choix, ","), ID: c.Membre.ID}); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Flash(w, "Notifications enregistrées ✓")
	a.Rediriger(w, r, "/moi")
}
