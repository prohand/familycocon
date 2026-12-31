// SPDX-License-Identifier: GPL-3.0-or-later

// Package contacts : le carnet de la famille et ses vues.
//   - Contacts : le carnet central (téléphones, e-mail, adresse, société,
//     favoris, groupes) ; import et export vCard ;
//   - Adresses : les contacts qui ont une adresse postale (avec un plan) ;
//   - Anniversaires : les dates des proches et des membres, l'âge qu'ils
//     auront, des idées de cadeaux, et des rappels (accueil, notifications).
//
// Les prestataires sont des contacts « pro » (module Prestataires, paquet
// foyer) ; Animaux, Véhicules et Agenda peuvent citer un contact.
//
// Droits : tout le monde consulte, ajoute et corrige ; seuls les parents
// suppriment, importent et exportent.
package contacts

import (
	"context"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Module : Contacts, Adresses et Anniversaires.
type Module struct {
	a *appli.App
	// naissances : contacts qui ont une date de naissance, lus une seule fois
	// par requête (tuile de l'accueil et « À venir »).
	naissances appli.MemoRequete[[]donnees.Contact]
}

const (
	modContacts     = "contacts"
	modAdresses     = "adresses"
	modAnniv        = "anniversaires"
	modPrestataires = "prestataires"
)

// Relations proposées.
var Relations = []struct{ Cle, Nom, Emoji string }{
	{"famille", "Famille", "👪"}, {"ami", "Amis", "🤝"}, {"voisin", "Voisins", "🏘️"},
	{"ecole", "École", "🏫"}, {"travail", "Travail", "💼"}, {"pro", "Professionnels", "🧰"}, {"autre", "Autres", "📇"},
}

func relationValide(r string) bool {
	for _, x := range Relations {
		if x.Cle == r {
			return true
		}
	}
	return false
}

// Metiers proposés pour les contacts pros (saisie libre possible).
var Metiers = []string{"Plombier", "Électricien", "Chauffagiste", "Ramoneur", "Jardinier", "Femme / homme de ménage",
	"Nounou", "Baby-sitter", "Médecin", "Dentiste", "Pédiatre", "Vétérinaire", "Garagiste", "Assurance", "Serrurier",
	"Peintre", "Menuisier", "Informaticien", "Coiffeur", "Banque", "Notaire", "Syndic", "Kinésithérapeute", "Orthophoniste"}

// Brancher ajoute les routes des trois modules.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /contacts", modContacts, appli.Membre, m.pageContacts)
	// Quatre modules pour les mêmes fiches : seul le premier ouvert répond
	// (Prestataires sans Contacts se cherche aussi, et rien en double).
	modules := []string{modContacts, modAdresses, modAnniv, modPrestataires}
	for _, module := range modules {
		a.AjouterRecherche(module, func(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
			if i := slices.IndexFunc(modules, c.Voit); modules[i] != module {
				return nil, nil
			}
			return m.chercher(ctx, c, q)
		})
	}
	a.Route("GET /contacts/export.vcf", modContacts, appli.Parent, m.exporter)
	a.Route("POST /contacts/import", modContacts, appli.Parent, m.importer)
	a.Route("GET /adresses", modAdresses, appli.Membre, m.pageAdresses)
	a.Route("GET /anniversaires", modAnniv, appli.Membre, m.pageAnniversaires)
	// Fiches : communes aux modules (l'un d'eux doit être activé).
	a.Route("GET /contacts/nouveau", "", appli.Membre, m.formulaire)
	a.Route("POST /contacts", "", appli.Membre, m.creer)
	a.Route("GET /contacts/{id}", "", appli.Membre, m.fiche)
	a.Route("GET /contacts/{id}/modifier", "", appli.Membre, m.formulaire)
	a.Route("POST /contacts/{id}", "", appli.Membre, m.modifier)
	a.Route("POST /contacts/{id}/favori", "", appli.Membre, m.favori)
	a.Route("POST /contacts/{id}/supprimer", "", appli.Parent, m.supprimer)
	a.Route("POST /contacts/{id}/fusionner", "", appli.Parent, m.fusionner)

	a.AjouterCorbeille(appli.GenreCorbeille{Cle: modContacts, Emoji: "👤", Nom: "Contact", Module: modContacts, Table: "contacts", Max: ContactsMax,
		Parties: []appli.PartieCorbeille{
			{Table: "evenements_contacts", Colonne: "contact_id", De: "contacts"},
			// Suivi des interventions d'un prestataire.
			{Table: "echeances", Colonne: "objet_id", De: "contacts", Module: modPrestataires},
			{Table: "carnet", Colonne: "objet_id", De: "contacts", Module: modPrestataires},
			{Table: "pieces", Colonne: "carnet_id", De: "carnet"},
			{Table: "pieces_jointes", Colonne: "objet_id", De: "carnet", Module: "carnet"},
		},
		Citations: []appli.CitationCorbeille{
			{Table: "vehicules", Colonne: "garage_id"}, {Table: "vehicules", Colonne: "assureur_id"},
			{Table: "animaux", Colonne: "veterinaire_id"}, {Table: "garanties", Colonne: "magasin_id"},
			{Table: "activites", Colonne: "contact_id"},
		},
		Voir: actif,
		URL:  func(id int64) string { return "/contacts/" + strconv.FormatInt(id, 10) }})

	a.AjouterResume(modContacts, m.resumeContacts)
	a.AjouterResume(modAdresses, m.resumeAdresses)
	a.AjouterResume(modAnniv, m.resumeAnniv)
	a.AjouterEcheances(modAnniv, m.echeances)
	a.AjouterAction(appli.Ajout{Module: modContacts, Emoji: "👥", Texte: "Un contact", URL: "/contacts/nouveau"})
	a.AjouterAction(appli.Ajout{Module: modAnniv, Emoji: "🎂", Texte: "Un anniversaire", URL: "/contacts/nouveau?anniv=1"})
}

// actif : l'un des modules qui montrent des contacts est-il activé ?
func actif(c *appli.Contexte) bool {
	return c.Actif(modContacts) || c.Actif(modAdresses) || c.Actif(modAnniv) || c.Actif(modPrestataires)
}

// peutVoir : ce contact peut-il être ouvert, selon les modules activés ?
// Prestataires seul ne montre que les contacts « pro ».
func peutVoir(c *appli.Contexte, ct donnees.Contact) bool {
	return carnetActif(c) || (ct.Pro == 1 && c.Actif(modPrestataires))
}

// PeutVoir : pour les autres modules (listes de choix, contact cité sur une
// fiche). Seuls pro et les modules ouverts comptent.
func PeutVoir(c *appli.Contexte, pro int64) bool { return peutVoir(c, donnees.Contact{Pro: pro}) }

// carnetActif : un module qui montre tout le carnet (ou ses fiches) est activé.
func carnetActif(c *appli.Contexte) bool {
	return c.Actif(modContacts) || c.Actif(modAdresses) || c.Actif(modAnniv)
}

// NumeroCompare : le numéro pour chercher ou comparer. « +33 6 12… » et
// « 0033 6 12… » sont le « 06 12… » d'un autre carnet.
func NumeroCompare(t string) string {
	n := LienTel(t)
	for _, p := range []string{"+33", "0033"} {
		if s, ok := strings.CutPrefix(n, p); ok {
			return "0" + strings.TrimPrefix(s, "0")
		}
	}
	return n
}

// LienTel : « 06 12 34 56 78 » → « 0612345678 » (chiffres et + au début).
// « +33 (0)6 12… » : le (0) ne se compose pas depuis un numéro international.
func LienTel(t string) string {
	if s := strings.Join(strings.Fields(t), ""); strings.HasPrefix(s, "+") || strings.HasPrefix(s, "(+") || strings.HasPrefix(s, "00") {
		t = strings.Replace(s, "(0)", "", 1)
	}
	var b []rune
	for _, r := range t {
		if (r >= '0' && r <= '9') || (r == '+' && len(b) == 0) {
			b = append(b, r)
		}
	}
	return string(b)
}

// PremierTel : le premier numéro connu (mobile, fixe, travail).
func PremierTel(mobile, fixe, travail string) string {
	for _, t := range []string{mobile, fixe, travail} {
		if t != "" {
			return t
		}
	}
	return ""
}

// NormaliserSite : vide, ou une adresse http(s) de 300 caractères au plus
// (« exemple.fr » devient « https://exemple.fr »). ok = faux si invalide.
func NormaliserSite(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(s) > 300 {
		return "", false
	}
	return u.String(), true
}

// SiteSur : le site pour un lien, seulement s'il est en http(s) (vérifié à
// l'enregistrement, revérifié ici).
func SiteSur(s string) template.URL {
	u, err := url.Parse(s)
	if s == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return template.URL(u.String()) // #nosec G203 -- schéma vérifié
}

// LienMail : « mailto: » pour une adresse (échappée : pas de « ?cc=… »
// ni de « &body=… » glissés dans l'adresse).
func LienMail(email string) template.URL {
	if !EmailValide(email) {
		return ""
	}
	// PathEscape échappe « ? » (début des champs cc, body…) ; « & » en plus, par prudence.
	return template.URL("mailto:" + strings.ReplaceAll(url.PathEscape(email), "&", "%26")) // #nosec G203 -- adresse échappée
}

// EmailValide : une adresse plausible (un « @ », pas d'espace ni de < > ").
func EmailValide(email string) bool {
	return strings.Contains(email, "@") && !strings.ContainsAny(email, " <>\"")
}

// LienCarte : le plan OpenStreetMap d'une adresse postale.
func LienCarte(adresse string) string {
	return "https://www.openstreetmap.org/search?query=" + strings.ReplaceAll(url.QueryEscape(strings.ReplaceAll(adresse, "\n", ", ")), "+", "%20")
}
