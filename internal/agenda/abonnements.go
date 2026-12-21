// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Abonnement à un agenda externe : un parent colle le lien .ics de l'école
// (ou du club, des vacances scolaires…). Le serveur le relit toutes les
// 6 heures et met ses événements dans l'agenda, en lecture seule. Supprimer
// l'abonnement les retire.
//
// Le serveur va chercher une adresse donnée par un utilisateur : il ne doit
// pas pouvoir servir à lire le réseau interne (box, NAS, autres services du
// serveur). D'où : http ou https seulement, aucune adresse privée ou locale
// (vérifiée au moment de la connexion, redirections comprises), pas de
// proxy, 20 s et 2 Mo au plus.

const (
	abonnementsMax   = 10                     // par famille
	icsTailleMax     = 2 << 20                // 2 Mo
	icsDelai         = 20 * time.Second       // téléchargement complet
	icsRelecture     = 6 * time.Hour          // relecture normale
	icsReessai       = time.Hour              // après une erreur
	icsMoisAvant     = 3                      // événements gardés : 3 mois en arrière…
	icsMoisApres     = 18                     // … 18 mois en avant
	icsParMinute     = 5                      // relectures au plus par minute (tâche de fond)
	icsNomMax        = 60                     // nom de l'abonnement
	icsURLMax        = 2000                   // longueur du lien
	icsAgentUtilisat = "FamilyCocon (agenda)" // en-tête User-Agent
)

// icsPermettreLocal : les tests lisent un serveur sur 127.0.0.1.
var icsPermettreLocal = false

// errAdresseInterne : l'adresse visée est privée ou locale.
var errAdresseInterne = errors.New("adresse interne refusée")

// adresseInterdite : boucle locale, réseau privé, lien local, CGNAT,
// multicast, réservées… Seules les adresses publiques sont permises.
func adresseInterdite(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, p := range plagesInterdites {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

var plagesInterdites = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),      // « ce réseau »
	netip.MustParsePrefix("100.64.0.0/10"),  // CGNAT (et Tailscale)
	netip.MustParsePrefix("192.0.0.0/24"),   // réservé IETF
	netip.MustParsePrefix("198.18.0.0/15"),  // bancs de test
	netip.MustParsePrefix("240.0.0.0/4"),    // réservé, et 255.255.255.255
	netip.MustParsePrefix("64:ff9b::/96"),   // NAT64 (peut viser une adresse privée)
	netip.MustParsePrefix("64:ff9b:1::/48"), // NAT64 local
	netip.MustParsePrefix("2002::/16"),      // 6to4 (idem)
}

// clientICS : client HTTP qui refuse les adresses internes. Le contrôle se
// fait sur l'adresse réellement jointe (après la résolution DNS) : un nom
// qui pointe vers 192.168.x.x est refusé, même après une redirection.
// permettreLocal sert aux tests (serveur sur 127.0.0.1).
func clientICS(permettreLocal bool) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, adresse string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(adresse)
		if err != nil {
			return errAdresseInterne
		}
		if !permettreLocal && adresseInterdite(ap.Addr()) {
			return errAdresseInterne
		}
		return nil
	}}
	t := &http.Transport{
		Proxy:                 nil, // pas de proxy : il contournerait le contrôle des adresses
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          1,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{Transport: t, Timeout: icsDelai, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("trop de redirections")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("redirection refusée")
		}
		return nil
	}}
}

// lienICS : vérifie et normalise le lien collé (webcal:// devient https://).
func lienICS(s string) (string, string) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > icsURLMax {
		return "", "Collez le lien de l'agenda (il finit souvent par .ics)."
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "Ce lien n'est pas valide."
	}
	switch strings.ToLower(u.Scheme) {
	case "webcal", "webcals":
		u.Scheme = "https"
	case "http", "https":
		u.Scheme = strings.ToLower(u.Scheme)
	default:
		return "", "Le lien doit commencer par https://, http:// ou webcal://."
	}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil && adresseInterdite(a) && !icsPermettreLocal {
		return "", "Les adresses du réseau local ne sont pas permises."
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return "", "Les adresses du réseau local ne sont pas permises."
	}
	u.Fragment = ""
	return u.String(), ""
}

// hote : le nom du site, seul montré et écrit au journal (le chemin peut
// contenir un jeton secret).
func hote(lien string) string {
	if u, err := url.Parse(lien); err == nil {
		return u.Hostname()
	}
	return "?"
}

// telechargerICS : le fichier, ou un message d'erreur compréhensible.
func (m *Module) telechargerICS(ctx context.Context, lien string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lien, nil)
	if err != nil {
		return nil, errors.New("lien invalide")
	}
	req.Header.Set("User-Agent", icsAgentUtilisat)
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")
	rep, err := m.clientICS.Do(req)
	if err != nil {
		var dns *net.DNSError
		switch {
		case errors.Is(err, errAdresseInterne):
			return nil, errAdresseInterne
		case errors.As(err, &dns):
			return nil, errors.New("site introuvable")
		case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout"):
			return nil, errors.New("le site ne répond pas")
		}
		return nil, errors.New("connexion impossible")
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("le site a répondu %d", rep.StatusCode)
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, icsTailleMax+1))
	if err != nil {
		return nil, errors.New("lecture interrompue")
	}
	if len(corps) > icsTailleMax {
		return nil, errors.New("fichier trop gros (plus de 2 Mo)")
	}
	debut := strings.TrimSpace(strings.TrimPrefix(string(corps[:min(len(corps), 64)]), "\ufeff"))
	if !strings.HasPrefix(strings.ToUpper(debut), "BEGIN:VCALENDAR") {
		return nil, errors.New("ce n'est pas un agenda .ics")
	}
	return corps, nil
}

// relire : télécharge l'agenda et remplace ses événements. En cas d'erreur,
// les anciens restent et l'erreur est notée (nouvel essai dans 1 heure).
func (m *Module) relire(ctx context.Context, ab donnees.AgendaAbonnement, lieu *time.Location) error {
	maintenant := time.Now()
	noter := func(q *donnees.Queries, erreur string, nb int64, lu time.Time) error {
		return q.NoterLectureIcs(ctx, donnees.NoterLectureIcsParams{LuLe: lu.Unix(), Erreur: erreur, Nb: nb, ID: ab.ID})
	}
	echec := func(err error) error {
		m.a.Journal.Warn("agenda externe : lecture impossible", "abonnement", ab.ID, "site", hote(ab.Url), "erreur", err)
		// lu_le reculé : nouvel essai dans icsReessai.
		if e := noter(m.a.Q, err.Error(), ab.Nb, maintenant.Add(icsReessai-icsRelecture)); e != nil {
			m.a.Journal.Error("agenda externe", "erreur", e)
		}
		return err
	}
	corps, err := m.telechargerICS(ctx, ab.Url)
	if err != nil {
		return echec(err)
	}
	ici := maintenant.In(lieu)
	evts, err := lireICS(strings.NewReader(string(corps)), lieu, ici.AddDate(0, -icsMoisAvant, 0), ici.AddDate(0, icsMoisApres, 0))
	if err != nil {
		return echec(errors.New("fichier illisible"))
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.EffacerEvenementsAbonnement(ctx, sql.NullInt64{Int64: ab.ID, Valid: true}); err != nil {
			return err
		}
		for _, e := range evts {
			id, err := q.CreerEvenementExterne(ctx, donnees.CreerEvenementExterneParams{FamilleID: ab.FamilleID, Titre: e.Titre,
				Lieu: e.Lieu, Note: e.Note, Debut: e.Debut.Unix(), Fin: e.Fin.Unix(), Journee: bool01(e.Journee),
				Repetition: e.Repetition, RepetitionFin: e.RepFin, AbonnementID: sql.NullInt64{Int64: ab.ID, Valid: true},
				CreeLe: maintenant.Unix()})
			if err != nil {
				return err
			}
			for _, j := range e.Exclus {
				if err := q.AjouterException(ctx, donnees.AjouterExceptionParams{EvenementID: id, Jour: j}); err != nil {
					return err
				}
			}
		}
		return noter(q, "", int64(len(evts)), maintenant)
	})
	if err != nil {
		return echec(errors.New("enregistrement impossible"))
	}
	// Les pages ouvertes de l'agenda se mettent à jour.
	m.a.Direct.PublierPour(ab.FamilleID, appli.Message{Module: mod}, nil)
	return nil
}

// lieuFamille : le fuseau de la famille (celui du serveur s'il est inconnu).
func (m *Module) lieuFamille(ctx context.Context, famille int64) *time.Location {
	if f, err := m.a.Q.FamilleParID(ctx, famille); err == nil {
		if l, err := time.LoadLocation(f.Fuseau); err == nil {
			return l
		}
	}
	return time.Local
}

// relireEnFond : tâche de chaque minute. Relit les abonnements dont la
// dernière lecture date de plus de 6 heures, quelques-uns à la fois, sans
// bloquer les autres tâches (rappels).
func (m *Module) relireEnFond(ctx context.Context, maintenant time.Time) {
	if !m.relecture.TryLock() {
		return // la relecture précédente n'est pas finie
	}
	go func() {
		defer m.relecture.Unlock()
		// Une panique (fichier très abîmé…) est notée au journal au lieu
		// d'arrêter tout le serveur (tâche lancée hors de la tâche de fond).
		defer func() {
			if v := recover(); v != nil {
				m.a.Journal.Error("panique dans la relecture des agendas externes", "erreur", v, "pile", string(debug.Stack()))
			}
		}()
		vus := map[int64]bool{}
		for range icsParMinute {
			ab, err := m.a.Q.AbonnementIcsARelire(ctx, maintenant.Add(-icsRelecture).Unix())
			if err != nil {
				if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
					m.a.Journal.Error("agenda externe", "erreur", err)
				}
				return
			}
			if vus[ab.ID] {
				return // déjà relu à ce passage
			}
			vus[ab.ID] = true
			m.relire(ctx, ab, m.lieuFamille(ctx, ab.FamilleID)) //nolint:errcheck // erreur notée sur l'abonnement
		}
	}()
}

// ---- Pages ----

type ligneAbonnement struct {
	ID     int64
	Nom    string
	Site   string
	Nb     int64
	LuLe   string
	Erreur string
}

type vueAbonnements struct {
	Abonnements   []ligneAbonnement
	Plein         bool
	Nom, Lien     string // saisie à garder après une erreur
	Erreur        string
	Zone          string // zone des vacances choisie (« a », « » : aucune)
	Zones, Feries any    // choix proposés
}

func (m *Module) pageAbonnements(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.afficherAbonnements(w, r, c, vueAbonnements{})
}

func (m *Module) afficherAbonnements(w http.ResponseWriter, r *http.Request, c *appli.Contexte, v vueAbonnements) {
	l, err := m.a.Q.AbonnementsIcs(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.Zones, v.Feries = zonesVacances, choixFeries
	for _, ab := range l {
		if ab.Genre == genreVacances {
			for _, z := range zonesVacances {
				if strings.HasSuffix(ab.Url, "/"+z.Fichier) {
					v.Zone = z.Cle
				}
			}
		}
		x := ligneAbonnement{ID: ab.ID, Nom: ab.Nom, Site: hote(ab.Url), Nb: ab.Nb, Erreur: ab.Erreur}
		if ab.LuLe > 0 && ab.Erreur == "" {
			t := c.Heure(ab.LuLe)
			x.LuLe = appli.Minuscule(appli.DateLongue(t)) + " à " + t.Format("15:04")
		}
		v.Abonnements = append(v.Abonnements, x)
	}
	v.Plein = len(l) >= abonnementsMax
	m.a.Afficher(w, r, c, "agenda/abonnements", "Vacances et agendas externes", mod, v)
}

func (m *Module) creerAbonnement(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	v := vueAbonnements{Nom: strings.TrimSpace(r.FormValue("nom")), Lien: strings.TrimSpace(r.FormValue("url"))}
	lien, msg := lienICS(v.Lien)
	switch {
	case msg != "":
		v.Erreur = msg
	case v.Nom == "":
		v.Erreur = "Donnez un nom à cet agenda (ex. « École »)."
	case len([]rune(v.Nom)) > icsNomMax:
		v.Erreur = "Nom trop long."
	}
	if n, err := m.a.Q.CompterAbonnementsIcs(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= abonnementsMax {
		v.Erreur = fmt.Sprintf("%d agendas au plus.", abonnementsMax)
	}
	if v.Erreur != "" {
		m.afficherAbonnements(w, r, c, v)
		return
	}
	ab, err := m.a.Q.CreerAbonnementIcs(ctx, donnees.CreerAbonnementIcsParams{FamilleID: c.Famille.ID, Nom: v.Nom, Url: lien,
		CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Journal.Info("agenda externe ajouté", "membre", c.Membre.ID, "site", hote(lien))
	m.relireEtDire(w, r, c, ab)
}

// relireEtDire : relit tout de suite et dit le résultat.
func (m *Module) relireEtDire(w http.ResponseWriter, r *http.Request, c *appli.Contexte, ab donnees.AgendaAbonnement) {
	if err := m.relire(r.Context(), ab, c.Lieu); err != nil {
		m.a.Flash(w, "⚠️ « "+ab.Nom+" » : "+err.Error()+". Nouvel essai dans 1 heure.")
	} else if n, err := m.a.Q.AbonnementIcsParID(r.Context(), donnees.AbonnementIcsParIDParams{ID: ab.ID, FamilleID: c.Famille.ID}); err == nil {
		m.a.Flash(w, "« "+ab.Nom+" » : "+appli.Pluriel(int(n.Nb), "événement", "événements")+" ✓")
	}
	m.a.Rediriger(w, r, "/agenda/abonnements")
}

func (m *Module) abonnement(r *http.Request, c *appli.Contexte) (donnees.AgendaAbonnement, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.AgendaAbonnement{}, sql.ErrNoRows
	}
	return m.a.Q.AbonnementIcsParID(r.Context(), donnees.AbonnementIcsParIDParams{ID: id, FamilleID: c.Famille.ID})
}

func (m *Module) relireAbonnement(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ab, err := m.abonnement(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Agenda introuvable.")
		return
	}
	m.relireEtDire(w, r, c, ab)
}

func (m *Module) supprimerAbonnement(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ab, err := m.abonnement(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Agenda introuvable.")
		return
	}
	// Les événements partent avec (ON DELETE CASCADE).
	if err := m.a.Q.SupprimerAbonnementIcs(r.Context(), donnees.SupprimerAbonnementIcsParams{ID: ab.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Agenda « "+ab.Nom+" » retiré")
	m.a.Rediriger(w, r, "/agenda/abonnements")
}

// nomAbonnement : « École » pour un événement venu d'un agenda externe.
func (m *Module) nomAbonnement(ctx context.Context, c *appli.Contexte, e donnees.Evenement) string {
	if !e.AbonnementID.Valid {
		return ""
	}
	ab, err := m.a.Q.AbonnementIcsParID(ctx, donnees.AbonnementIcsParIDParams{ID: e.AbonnementID.Int64, FamilleID: c.Famille.ID})
	if err != nil {
		return "agenda externe"
	}
	return ab.Nom
}
