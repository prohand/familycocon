// SPDX-License-Identifier: GPL-3.0-or-later

// Package dehors : lire une page ou un fichier sur Internet à une adresse
// donnée par un membre (agenda .ics, recette d'un site).
//
// Le serveur va chercher une adresse donnée par un utilisateur : il ne doit
// pas pouvoir servir à lire le réseau interne (box, NAS, autres services du
// serveur). D'où : http ou https seulement, aucune adresse privée ou locale
// (vérifiée au moment de la connexion, redirections comprises), pas de
// proxy, durée et taille bornées.
package dehors

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// LienMax : longueur d'un lien.
const LienMax = 2000

// ErrAdresseInterne : l'adresse visée est privée ou locale.
var ErrAdresseInterne = errors.New("adresse interne refusée")

// ErrTropGros : la réponse dépasse la taille permise.
var ErrTropGros = errors.New("fichier trop gros")

// ErrAbsent : rien à cette adresse (404).
var ErrAbsent = errors.New("le site a répondu 404")

// AdresseInterdite : boucle locale, réseau privé, lien local, CGNAT,
// multicast, réservées… Seules les adresses publiques sont permises.
func AdresseInterdite(a netip.Addr) bool {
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

// Client : client HTTP qui refuse les adresses internes. Le contrôle se
// fait sur l'adresse réellement jointe (après la résolution DNS) : un nom
// qui pointe vers 192.168.x.x est refusé, même après une redirection.
// permettreLocal sert aux tests (serveur sur 127.0.0.1).
func Client(permettreLocal bool, delai time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, adresse string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(adresse)
		if err != nil {
			return ErrAdresseInterne
		}
		if !permettreLocal && AdresseInterdite(ap.Addr()) {
			return ErrAdresseInterne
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
	return &http.Client{Transport: t, Timeout: delai, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("trop de redirections")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("redirection refusée")
		}
		return nil
	}}
}

// Lien vérifie et normalise un lien collé (webcal:// devient https://).
// message : la raison d'un refus (vide : tout va bien).
func Lien(s string, permettreLocal bool) (lien, message string) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > LienMax {
		return "", "Collez un lien (2000 caractères au plus)."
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
		return "", "Le lien doit commencer par https:// ou http://."
	}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil && AdresseInterdite(a) && !permettreLocal {
		return "", "Les adresses du réseau local ne sont pas permises."
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return "", "Les adresses du réseau local ne sont pas permises."
	}
	u.Fragment = ""
	return u.String(), ""
}

// Hote : le nom du site, seul montré et écrit au journal (le chemin peut
// contenir un jeton secret).
func Hote(lien string) string {
	if u, err := url.Parse(lien); err == nil {
		return u.Hostname()
	}
	return "?"
}

// Lire : le contenu à cette adresse (tailleMax octets au plus, sinon
// ErrTropGros), ou un message d'erreur compréhensible.
func Lire(ctx context.Context, client *http.Client, lien, agent, accept string, tailleMax int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lien, nil)
	if err != nil {
		return nil, errors.New("lien invalide")
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", accept)
	rep, err := client.Do(req)
	if err != nil {
		var dns *net.DNSError
		switch {
		case errors.Is(err, ErrAdresseInterne):
			return nil, ErrAdresseInterne
		case errors.As(err, &dns):
			return nil, errors.New("site introuvable")
		case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout"):
			return nil, errors.New("le site ne répond pas")
		}
		return nil, errors.New("connexion impossible")
	}
	defer rep.Body.Close()
	if rep.StatusCode == http.StatusNotFound {
		return nil, ErrAbsent
	}
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("le site a répondu %d", rep.StatusCode)
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, tailleMax+1))
	if err != nil {
		return nil, errors.New("lecture interrompue")
	}
	if int64(len(corps)) > tailleMax {
		return nil, ErrTropGros
	}
	return corps, nil
}
