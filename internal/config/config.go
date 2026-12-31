// SPDX-License-Identifier: GPL-3.0-or-later

// Package config lit la configuration dans les variables d'environnement
// (fichier .env chargé par Docker Compose). Tout a une valeur par défaut
// raisonnable : seule FC_URL_PUBLIQUE est à régler en production.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Inscriptions : qui peut créer une nouvelle famille.
const (
	InscriptionPremiere = "premiere" // seulement tant qu'aucune famille n'existe (défaut)
	InscriptionOuverte  = "ouverte"  // tout le monde (serveur partagé entre plusieurs familles)
	InscriptionFermee   = "fermee"   // personne
)

// Config : réglages du serveur.
type Config struct {
	Adresse      string         // adresse d'écoute, ex. « :8080 »
	Donnees      string         // dossier des données (base, sauvegardes, clés)
	URLPublique  *url.URL       // adresse vue par les navigateurs (liens d'invitation, cookies Secure)
	Proxys       []netip.Prefix // reverse proxys de confiance (X-Forwarded-For lu seulement venant d'eux)
	Inscriptions string         // premiere | ouverte | fermee
	NiveauLogs   slog.Level
	FormatLogs   string        // json | texte
	SauvegardeA  string        // heure de la sauvegarde automatique (« 03:30 »), vide = aucune
	SauvegardeNb int           // nombre de sauvegardes automatiques gardées
	DureeSession time.Duration // sans visite pendant ce temps, la session expire
	SessionMax   time.Duration // durée maximale d'une session, même utilisée chaque jour
	ContactPush  string        // adresse « mailto: » ou « https: » transmise aux services de push (VAPID)
	// JetonMetriques ouvre GET /metrics (Prometheus) ; vide : page absente.
	// Jamais écrit au journal.
	JetonMetriques string
	// OpenFoodFacts : le nom d'un code-barres inconnu est demandé à Open Food
	// Facts (le numéro seulement). Coupé par défaut.
	OpenFoodFacts bool
	// Copie de chaque sauvegarde automatique hors de la maison (stockage
	// compatible S3), chiffrée avec CleSauvegarde. nil : pas d'envoi.
	S3            *S3
	CleSauvegarde []byte // 32 octets (FC_SAUVEGARDE_CLE, en base64)
}

// S3 : un compartiment compatible S3 (Scaleway, OVH, Backblaze B2, MinIO
// sur un NAS…). Rien n'y est jamais effacé : la durée de conservation se
// règle sur le compartiment (règle de cycle de vie), et la clé peut n'avoir
// que le droit d'écrire.
type S3 struct {
	Adresse   string // https://s3.fr-par.scw.cloud
	Region    string // fr-par
	Seau      string // nom du compartiment
	Prefixe   string // dossier dans le compartiment, ex. familycocon/
	CleAcces  string // identifiant de la clé (pas secret)
	Secret    string // clé secrète (jamais écrite au journal)
	StyleHote bool   // https://seau.adresse/… au lieu de https://adresse/seau/…
}

// CookieSecurise : cookies « Secure » dès que l'adresse publique est en https.
func (c *Config) CookieSecurise() bool { return c.URLPublique.Scheme == "https" }

// Lire construit la configuration depuis l'environnement.
func Lire() (*Config, error) {
	return LireDepuis(os.Getenv)
}

// LireDepuis : comme Lire, avec une fonction de lecture (pour les tests).
func LireDepuis(env func(string) string) (*Config, error) {
	val := func(nom, defaut string) string {
		if v := strings.TrimSpace(env(nom)); v != "" {
			return v
		}
		return defaut
	}
	var errs []error
	c := &Config{
		Adresse:      val("FC_ADRESSE", ":8080"),
		Donnees:      val("FC_DONNEES", "./donnees"),
		Inscriptions: val("FC_INSCRIPTIONS", InscriptionPremiere),
		FormatLogs:   val("FC_FORMAT_LOGS", "texte"),
		SauvegardeA:  val("FC_SAUVEGARDE_HEURE", "03:30"),
		ContactPush:  val("FC_CONTACT_PUSH", ""),

		JetonMetriques: val("FC_METRICS_JETON", ""),
	}

	u, err := url.Parse(val("FC_URL_PUBLIQUE", "http://localhost:8080"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, errors.New("FC_URL_PUBLIQUE : adresse http(s) complète attendue, ex. https://famille.exemple.fr"))
		u = &url.URL{Scheme: "http", Host: "localhost:8080"}
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		// Routes, cookies « __Host- » et manifeste sont à la racine du site.
		errs = append(errs, errors.New("FC_URL_PUBLIQUE : l'adresse du site seulement, sans chemin (ex. https://famille.exemple.fr, pas …/cocon)"))
		u = &url.URL{Scheme: u.Scheme, Host: u.Host}
	}
	// Port par défaut écrit (« …:443 ») : retiré, comme dans le navigateur,
	// sinon l'origine des passkeys ne correspond pas.
	if p := u.Port(); (u.Scheme == "https" && p == "443") || (u.Scheme == "http" && p == "80") {
		u.Host = strings.TrimSuffix(u.Host, ":"+p)
	}
	c.URLPublique = u
	// Le chemin de la base entre dans une adresse SQLite (« file:…?… ») et
	// dans VACUUM INTO '…' : ces caractères le casseraient.
	if strings.ContainsAny(c.Donnees, "?#'") {
		errs = append(errs, errors.New("FC_DONNEES : le chemin ne doit contenir ni ?, ni #, ni apostrophe"))
	}

	for _, p := range strings.FieldsFunc(env("FC_PROXYS"), func(r rune) bool { return r == ',' || r == ' ' }) {
		pre, err := netip.ParsePrefix(p)
		if err != nil {
			// Une adresse seule est acceptée (ex. 172.18.0.2).
			a, err2 := netip.ParseAddr(p)
			if err2 != nil {
				errs = append(errs, fmt.Errorf("FC_PROXYS : %q n'est ni une adresse ni un réseau (ex. 172.18.0.0/16)", p))
				continue
			}
			pre = netip.PrefixFrom(a, a.BitLen())
		}
		c.Proxys = append(c.Proxys, pre.Masked())
	}

	switch c.Inscriptions {
	case InscriptionPremiere, InscriptionOuverte, InscriptionFermee:
	default:
		errs = append(errs, errors.New("FC_INSCRIPTIONS : premiere, ouverte ou fermee"))
	}

	if err := c.NiveauLogs.UnmarshalText([]byte(val("FC_NIVEAU_LOGS", "info"))); err != nil {
		errs = append(errs, errors.New("FC_NIVEAU_LOGS : debug, info, warn ou error"))
	}
	if c.FormatLogs != "json" && c.FormatLogs != "texte" {
		errs = append(errs, errors.New("FC_FORMAT_LOGS : json ou texte"))
	}

	if c.SauvegardeA == "non" {
		c.SauvegardeA = ""
	} else if _, err := time.Parse("15:04", c.SauvegardeA); err != nil {
		errs = append(errs, errors.New("FC_SAUVEGARDE_HEURE : heure HH:MM (ex. 03:30) ou « non »"))
	}
	n, err := strconv.Atoi(val("FC_SAUVEGARDE_GARDER", "7"))
	if err != nil || n < 1 || n > 365 {
		errs = append(errs, errors.New("FC_SAUVEGARDE_GARDER : nombre entre 1 et 365"))
	}
	c.SauvegardeNb = n

	j, err := strconv.Atoi(val("FC_DUREE_SESSION_JOURS", "90"))
	if err != nil || j < 1 || j > 400 {
		errs = append(errs, errors.New("FC_DUREE_SESSION_JOURS : nombre entre 1 et 400"))
	}
	c.DureeSession = time.Duration(j) * 24 * time.Hour

	// Pas réglée : un an, ou plus si FC_DUREE_SESSION_JOURS (permise jusqu'à
	// 400) le demande ; sinon le serveur ne démarrait pas.
	jm, err := strconv.Atoi(val("FC_SESSION_MAX_JOURS", strconv.Itoa(max(365, min(j, 400)))))
	if err != nil || jm < 1 || jm > 3650 || jm < j {
		errs = append(errs, errors.New("FC_SESSION_MAX_JOURS : nombre entre FC_DUREE_SESSION_JOURS et 3650"))
	}
	c.SessionMax = time.Duration(jm) * 24 * time.Hour

	switch val("FC_OPENFOODFACTS", "non") {
	case "oui":
		c.OpenFoodFacts = true
	case "non":
	default:
		errs = append(errs, errors.New("FC_OPENFOODFACTS : oui ou non"))
	}

	// Trop court, il se devinerait : /metrics n'a pas d'autre protection.
	if n := len(c.JetonMetriques); n > 0 && (n < 24 || strings.ContainsAny(c.JetonMetriques, " \t")) {
		errs = append(errs, errors.New("FC_METRICS_JETON : 24 caractères au moins, sans espace (créer avec : openssl rand -hex 32)"))
		c.JetonMetriques = ""
	}

	c.S3, c.CleSauvegarde = lireS3(env, val, &errs)

	if c.ContactPush == "" {
		c.ContactPush = "mailto:admin@" + u.Hostname()
	} else if strings.Contains(c.ContactPush, "@") && !strings.Contains(c.ContactPush, ":") {
		c.ContactPush = "mailto:" + c.ContactPush // adresse donnée sans « mailto: »
	}
	return c, errors.Join(errs...)
}

var reSeau = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

// lireS3 : l'envoi des sauvegardes vers un stockage S3, s'il est demandé
// (FC_S3_SEAU rempli). La clé de chiffrement est alors obligatoire : les
// données de la famille ne partent jamais en clair.
func lireS3(env func(string) string, val func(nom, defaut string) string, errs *[]error) (*S3, []byte) {
	if val("FC_S3_SEAU", "") == "" {
		return nil, nil
	}
	s := &S3{Adresse: strings.TrimSuffix(val("FC_S3_ADRESSE", ""), "/"), Region: val("FC_S3_REGION", ""), Seau: val("FC_S3_SEAU", ""),
		Prefixe: val("FC_S3_PREFIXE", "familycocon/"), CleAcces: val("FC_S3_CLE", ""), Secret: strings.TrimSpace(env("FC_S3_SECRET")),
		StyleHote: val("FC_S3_STYLE_HOTE", "non") == "oui"}
	u, err := url.Parse(s.Adresse)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.User != nil {
		*errs = append(*errs, errors.New("FC_S3_ADRESSE : adresse du service attendue, ex. https://s3.fr-par.scw.cloud"))
	}
	if s.Region == "" || s.CleAcces == "" || s.Secret == "" {
		*errs = append(*errs, errors.New("FC_S3_REGION, FC_S3_CLE et FC_S3_SECRET sont obligatoires avec FC_S3_SEAU"))
	}
	if !reSeau.MatchString(s.Seau) {
		*errs = append(*errs, errors.New("FC_S3_SEAU : nom de compartiment invalide (minuscules, chiffres, - et .)"))
	}
	if strings.Contains(s.Prefixe, "..") || strings.HasPrefix(s.Prefixe, "/") {
		*errs = append(*errs, errors.New("FC_S3_PREFIXE : chemin relatif sans « .. » (ex. familycocon/)"))
	}
	cle, err := base64.StdEncoding.DecodeString(strings.TrimSpace(env("FC_SAUVEGARDE_CLE")))
	if err != nil || len(cle) != 32 {
		*errs = append(*errs, errors.New("FC_SAUVEGARDE_CLE : 32 octets en base64 (créer avec : openssl rand -base64 32), obligatoire avec FC_S3_SEAU"))
		cle = nil
	}
	return s, cle
}
