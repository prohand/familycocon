// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"
)

// Intergiciels (« middlewares ») appliqués à toutes les requêtes, de
// l'extérieur vers l'intérieur : secours (panique), journal, en-têtes de
// sécurité, taille maximale du corps, protection contre les requêtes
// venues d'un autre site (CSRF).

// csp : seuls les fichiers du site sont permis. Pas de script ni de style
// écrit dans la page (« inline ») : une injection ne pourrait rien exécuter.
const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"

// TailleMaxCorps : 1 Mio, bien assez pour des formulaires.
const TailleMaxCorps = 1 << 20

// TailleMaxPublic : 16 Kio pour un formulaire envoyé sans être connecté
// (connexion, inscription, invitation, réponse à une fête). Go garde un
// formulaire en entier en mémoire : à 1 Mio chacun, une centaine d'envois en
// même temps suffisait à arrêter le conteneur (128 Mo).
const TailleMaxPublic = 16 << 10

// cheminsPublics : début des chemins où un inconnu peut envoyer un
// formulaire. Les autres refusent sans lire ce qui est envoyé.
var cheminsPublics = []string{"/connexion", "/inscription", "/invitation/", "/fete/"}

// TailleMaxImport : 8 Mio pour l'import d'un carnet vCard.
const TailleMaxImport = 8 << 20

// TailleMaxJoints : un envoi de pièces jointes (plusieurs fichiers de
// 10 Mo au plus, écrits sur le disque au fil de la lecture).
const TailleMaxJoints = 5*JointMax + 1<<20

// TailleMaxFuelio : 1 Gio pour une sauvegarde Fuelio avec ses photos
// (près de 300 Mo pour quelques années de tickets ; écrite sur le disque,
// jamais gardée en mémoire).
const TailleMaxFuelio = 1 << 30

// TailleMaxTududi : 512 Mio pour une sauvegarde de Tududi (ses pièces jointes
// sont dedans ; écrite sur le disque, lue petit à petit).
const TailleMaxTududi = 512 << 20

// enregistreur garde le statut renvoyé, pour le journal.
type enregistreur struct {
	http.ResponseWriter
	statut int
}

func (e *enregistreur) WriteHeader(s int) {
	if e.statut == 0 {
		e.statut = s
	}
	e.ResponseWriter.WriteHeader(s)
}

func (e *enregistreur) Write(b []byte) (int, error) {
	if e.statut == 0 {
		e.statut = http.StatusOK
	}
	return e.ResponseWriter.Write(b)
}

// Unwrap : permet à http.ResponseController d'atteindre Flush (SSE).
func (e *enregistreur) Unwrap() http.ResponseWriter { return e.ResponseWriter }

// Envelopper applique les intergiciels communs autour de h.
func (a *App) Envelopper(h http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.Journal.Warn("requête d'un autre site refusée (CSRF)", "chemin", cheminJournal(r.URL.Path), "ip", a.IPClient(r).String(),
			"origine", r.Header.Get("Origin"))
		http.Error(w, "Requête refusée", http.StatusForbidden)
	}))
	interne := protection.Handler(h)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		debut := time.Now()
		e := &enregistreur{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				a.Journal.Error("panique", "erreur", v, "chemin", cheminJournal(r.URL.Path), "pile", string(debug.Stack()))
				if e.statut == 0 {
					http.Error(e, "Erreur interne", http.StatusInternalServerError)
				}
			}
			a.compteurs.compterRequete(e.statut)
			a.Journal.Log(r.Context(), niveauRequete(r.URL.Path, e.statut), "requête", "methode", r.Method, "chemin", cheminJournal(r.URL.Path),
				"statut", e.statut, "duree_ms", time.Since(debut).Milliseconds(), "ip", a.IPClient(r).String())
		}()

		h := e.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		// Caméra permise à l'appli elle-même (scan des cartes et des tickets) :
		// avec hx-boost, la politique reste celle de la première page chargée,
		// la permettre sur une seule page ne marchait pas. Le navigateur
		// demande toujours l'accord avant de l'ouvrir.
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=(), payment=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		// Pages privées : jamais gardées par le navigateur (« Précédent »
		// après une déconnexion sur la tablette partagée ne remontre rien).
		// Les fichiers statiques remplacent cet en-tête (voir Statique.Servir).
		h.Set("Cache-Control", "no-store")
		// Appli privée : aucune page dans Google et les autres moteurs, même
		// celle de connexion.
		h.Set("X-Robots-Tag", "noindex, nofollow")
		// htmx ajoute l'adresse d'un formulaire à l'historique, même refusé :
		// « Précédent » ou « Recharger » demandait alors une page qui n'existe
		// qu'en envoi (« Method Not Allowed »). L'adresse reste celle de la page ;
		// un gestionnaire peut en donner une autre.
		if EstHtmx(r) && r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("HX-Push-Url", "false")
		}
		a.avertirProxy(r)
		if a.Config.CookieSecurise() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		taille := int64(TailleMaxCorps)
		if r.URL.Path == "/contacts/import" {
			taille = TailleMaxImport // carnet d'un téléphone (photos comprises)
			// 8 Mio sur une connexion mobile lente : plus que les 30 s du serveur.
			allongerDelais(w, 3*time.Minute)
		}
		// Pièces jointes, ou création d'un objet avec ses fichiers (note,
		// tâche, projet : voir joints_creation.go).
		if (r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/joints/")) || a.envoiCreationJoints(r) {
			taille = TailleMaxJoints // pièces jointes (10 Mo chacune, plusieurs à la fois)
			allongerDelais(w, 5*time.Minute)
		}
		if strings.HasPrefix(r.URL.Path, "/vehicules/") && strings.HasSuffix(r.URL.Path, "/fuelio") {
			taille = TailleMaxFuelio
			// Gros envoi, puis lecture des photos : 30 minutes au plus.
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(time.Now().Add(30 * time.Minute))
			_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Minute))
		}
		if r.Method == http.MethodPost && r.URL.Path == "/moi/tududi" {
			taille = TailleMaxTududi
			allongerDelais(w, 30*time.Minute)
		}
		// Un formulaire simple (urlencoded) est gardé en entier en mémoire
		// par Go : jamais plus de TailleMaxCorps, même sur un chemin d'envoi
		// de fichiers (ceux-là arrivent en multipart ou en flux brut).
		if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct == "application/x-www-form-urlencoded" {
			taille = min(taille, TailleMaxCorps)
		}
		for _, debut := range cheminsPublics {
			if strings.HasPrefix(r.URL.Path, debut) {
				taille = TailleMaxPublic
			}
		}
		r.Body = http.MaxBytesReader(e, r.Body, taille)
		interne.ServeHTTP(e, r)
	})
}

// allongerDelais : un envoi lent (gros fichiers sur une connexion mobile)
// dépasse les délais du serveur (lecture 30 s, écriture 60 s comptées dès
// les en-têtes). Les deux sont allongés : sinon l'envoi est enregistré mais
// la réponse est perdue, et le navigateur renvoie (doublons). L'écriture a
// une minute de plus, pour répondre après une lecture qui a pris tout son
// temps.
func allongerDelais(w http.ResponseWriter, lecture time.Duration) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(lecture))
	_ = rc.SetWriteDeadline(time.Now().Add(lecture + time.Minute))
}

// EnvoiLong : une réponse lourde (pièce jointe, photo, export) a dix minutes
// pour partir, pas une : sur une ligne lente (1 Mbit/s en montée), un PDF de
// 10 Mo était coupé en route.
func EnvoiLong(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
}

// IPClient : adresse du navigateur. Derrière un reverse proxy déclaré dans
// FC_PROXYS, on lit X-Forwarded-For de droite à gauche et on garde la
// première adresse qui n'est pas un proxy de confiance (un navigateur peut
// écrire ce qu'il veut à gauche de la liste).
func (a *App) IPClient(r *http.Request) netip.Addr {
	ip := ipDirecte(r)
	if !ip.IsValid() || !a.deConfiance(ip) {
		return ip
	}
	liste := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(liste) - 1; i >= 0; i-- {
		suivante, err := netip.ParseAddr(strings.TrimSpace(liste[i]))
		if err != nil {
			break
		}
		ip = suivante.Unmap()
		if !a.deConfiance(ip) {
			break
		}
	}
	return ip
}

// ipDirecte : l'adresse qui a ouvert la connexion (le navigateur, ou le
// reverse proxy).
func ipDirecte(r *http.Request) netip.Addr {
	hote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		hote = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(hote)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}

// avertirProxy : écrit une fois au journal qu'un reverse proxy n'est pas
// déclaré. Sans FC_PROXYS, tous les visiteurs ont l'adresse du proxy : les
// essais ratés d'un inconnu bloquent alors toute la famille. Seule une
// adresse du réseau interne compte : un inconnu sur Internet peut écrire
// l'en-tête X-Forwarded-For lui-même.
func (a *App) avertirProxy(r *http.Request) {
	if a.proxyAverti.Load() || r.Header.Get("X-Forwarded-For") == "" {
		return
	}
	ip := ipDirecte(r)
	if (ip.IsPrivate() || ip.IsLoopback()) && !a.deConfiance(ip) && a.proxyAverti.CompareAndSwap(false, true) {
		a.Journal.Warn("reverse proxy non déclaré : ajoutez son adresse à FC_PROXYS, sinon tous les visiteurs ont la même adresse et se bloquent entre eux",
			"proxy", ip.String())
	}
}

func (a *App) deConfiance(ip netip.Addr) bool {
	for _, p := range a.Config.Proxys {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// niveauRequete : le niveau de la ligne de journal d'une requête. Les
// requêtes qui réussissent sont en debug (sinon chaque page et chaque
// rafraîchissement remplirait le journal) ; les refus (401, 403, 404…) en
// info, utiles pour repérer des essais d'accès ; trop de tentatives (429)
// en warn ; les erreurs du serveur en error.
func niveauRequete(chemin string, statut int) slog.Level {
	switch {
	case statut >= 500:
		return slog.LevelError
	case statut == http.StatusTooManyRequests:
		return slog.LevelWarn
	case statut >= 400 && !strings.HasPrefix(chemin, "/statique/") && chemin != "/favicon.ico":
		return slog.LevelInfo
	}
	return slog.LevelDebug
}

// cheminsSecrets : débuts de chemin suivis d'un jeton secret (un lien
// d'invitation crée un compte pendant 7 jours ; le lien de l'agenda donne
// les événements ; le lien de la baby-sitter, la santé des enfants ; ceux d'une fête et du covoiturage, où sont les enfants ; le jeton d'annulation rend un objet supprimé).
var cheminsSecrets = []string{"/invitation/", "/ical/", "/soiree/", "/fete/", "/trajets/", "/annuler/"}

// cheminJournal : le chemin tel qu'écrit au journal, sans les jetons
// secrets (le journal peut partir vers CrowdSec, Loki…).
func cheminJournal(chemin string) string {
	for _, debut := range cheminsSecrets {
		if strings.HasPrefix(chemin, debut) && len(chemin) > len(debut) {
			return debut + "…"
		}
	}
	return chemin
}
