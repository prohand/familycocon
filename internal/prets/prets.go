// SPDX-License-Identifier: GPL-3.0-or-later

// Package prets : ce qu'on a prêté ou emprunté (« Perceuse, à Marc, depuis
// le 3 »), avec un rappel le jour où ça doit revenir.
//
// Droits : toute la famille voit, ajoute et note un retour ; un parent, ou
// qui l'a créé, modifie et supprime.
package prets

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Prêts.
type Module struct{ a *appli.App }

const mod = "prets"

// Bornes.
const (
	pretsMax   = 500 // par famille, rendus compris
	objetMax   = 80
	quiMax     = 60
	moisGardes = 24 // un objet rendu reste deux ans dans l'historique
	rendusVus  = 30
)

const formatJour = "2006-01-02"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /prets", mod, appli.Membre, m.page)
	a.Route("GET /prets/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /prets", mod, appli.Membre, m.creer)
	a.Route("GET /prets/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /prets/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /prets/{id}/rendu", mod, appli.Membre, m.rendu)
	a.Route("POST /prets/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterMinute(m.menage)
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🤝", Texte: "Un objet prêté ou emprunté", URL: "/prets/nouveau"})
}

// ligne : un objet prêté ou emprunté.
type ligne struct {
	donnees.Pret
	Depuis     string // « depuis le 03/12 »
	Retour     string // « Dans 3 jours », « En retard (12/11) »
	Rendu      string // « rendu le 20/12 »
	Retard     bool
	Modifiable bool
}

func (m *Module) enLigne(x donnees.Pret, c *appli.Contexte) ligne {
	maintenant := c.Maintenant()
	date := func(s string) string {
		j, err := time.ParseInLocation(formatJour, s, c.Lieu)
		if err != nil {
			return ""
		}
		return appli.DateCourte(j, maintenant)
	}
	l := ligne{Pret: x, Depuis: "depuis le " + date(x.Depuis), Modifiable: appli.PeutModifier(c, x.CreePar.Int64, x.CreePar.Valid)}
	if x.RenduLe != "" {
		l.Rendu = "rendu le " + date(x.RenduLe)
		return l
	}
	if j, err := time.ParseInLocation(formatJour, x.Retour, c.Lieu); err == nil {
		if l.Retard = x.Retour < repetition.CleJour(maintenant); l.Retard {
			l.Retour = "En retard (" + date(x.Retour) + ")"
		} else {
			l.Retour = "Retour : " + appli.Minuscule(appli.Quand(j, maintenant))
		}
	}
	return l
}

type vue struct {
	Pretes, Empruntes, Rendus []ligne
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.a.Q.PretsFamille(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v vue
	for _, x := range l {
		switch y := m.enLigne(x, c); {
		case x.RenduLe != "":
			if len(v.Rendus) < rendusVus {
				v.Rendus = append(v.Rendus, y)
			}
		case x.Emprunte == 1:
			v.Empruntes = append(v.Empruntes, y)
		default:
			v.Pretes = append(v.Pretes, y)
		}
	}
	m.a.Afficher(w, r, c, "prets/liste", "Prêts", mod, v)
}

type formPret struct {
	Nouveau          bool
	P                donnees.Pret
	Aujourdhui       string
	ObjetMax, QuiMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	auj := repetition.CleJour(c.Maintenant())
	f := formPret{Nouveau: r.PathValue("id") == "", Aujourdhui: auj, ObjetMax: objetMax, QuiMax: quiMax}
	titre := "Prêter, emprunter"
	if f.Nouveau {
		f.P = donnees.Pret{Depuis: auj}
	} else {
		x, ok := m.pret(w, r, c, true)
		if !ok {
			return
		}
		f.P, titre = x, x.Objet
	}
	m.a.Afficher(w, r, c, "prets/formulaire", titre, mod, f)
}

// pret : l'objet {id}. modifier : seulement si ce membre peut le modifier.
func (m *Module) pret(w http.ResponseWriter, r *http.Request, c *appli.Contexte, modifier bool) (donnees.Pret, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.PretParID(r.Context(), donnees.PretParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cet objet n'est plus dans la liste.")
		return x, false
	}
	if modifier && !appli.PeutModifier(c, x.CreePar.Int64, x.CreePar.Valid) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a noté) peut le modifier.")
		return x, false
	}
	return x, true
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func lire(r *http.Request, aujourdhui string) (x donnees.Pret, msg string) {
	x.Objet = strings.Join(strings.Fields(r.PostFormValue("objet")), " ")
	x.Qui = strings.Join(strings.Fields(r.PostFormValue("qui")), " ")
	x.Depuis, x.Retour = r.PostFormValue("depuis"), r.PostFormValue("retour")
	if r.PostFormValue("sens") == "emprunte" {
		x.Emprunte = 1
	}
	if x.Depuis == "" {
		x.Depuis = aujourdhui
	}
	valide := func(s string) bool {
		j, err := time.Parse(formatJour, s)
		return err == nil && j.Year() >= 2000 && j.Year() <= 2100
	}
	switch n, q := utf8.RuneCountInString(x.Objet), utf8.RuneCountInString(x.Qui); {
	case n < 1 || n > objetMax:
		return x, "L'objet doit faire entre 1 et 80 caractères."
	case q < 1 || q > quiMax:
		return x, "À qui ? (60 caractères au plus)"
	case !valide(x.Depuis) || x.Depuis > aujourdhui:
		return x, "Date de départ invalide (pas dans le futur)."
	case x.Retour != "" && !valide(x.Retour):
		return x, "Date de retour invalide."
	case x.Retour != "" && x.Retour < x.Depuis:
		return x, "Le retour doit être après le départ."
	}
	return x, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg := lire(r, repetition.CleJour(c.Maintenant()))
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterPrets(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= pretsMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 500 objets : supprimez-en d'abord.")
		return
	}
	if err := m.a.Q.CreerPret(ctx, donnees.CreerPretParams{FamilleID: c.Famille.ID, Objet: x.Objet, Emprunte: x.Emprunte, Qui: x.Qui, Depuis: x.Depuis,
		Retour: x.Retour, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Objet+" : c'est noté ✓")
	m.a.Rediriger(w, r, "/prets")
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.pret(w, r, c, true)
	if !ok {
		return
	}
	x, msg := lire(r, repetition.CleJour(c.Maintenant()))
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierPret(r.Context(), donnees.ModifierPretParams{Objet: x.Objet, Emprunte: x.Emprunte, Qui: x.Qui, Depuis: x.Depuis,
		Retour: x.Retour, ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, "/prets")
}

// rendu : l'objet est revenu (ou rendu à son propriétaire) ; annuler=1 : non,
// il est encore dehors.
func (m *Module) rendu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.pret(w, r, c, false)
	if !ok {
		return
	}
	jour, texte := repetition.CleJour(c.Maintenant()), x.Objet+" : rendu ✓"
	if r.PostFormValue("annuler") == "1" {
		jour, texte = "", x.Objet+" : pas encore rendu"
	}
	if err := m.a.Q.RendrePret(r.Context(), donnees.RendrePretParams{RenduLe: jour, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, "/prets")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.pret(w, r, c, true)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerPret(r.Context(), donnees.SupprimerPretParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Objet+" supprimé")
	m.a.Rediriger(w, r, "/prets")
}

// menage : une fois par jour, les objets rendus depuis longtemps.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if maintenant.Hour() != 3 || maintenant.Minute() != 10 {
		return
	}
	if err := m.a.Q.OublierPrets(ctx, repetition.CleJour(maintenant.AddDate(0, -moisGardes, 0))); err != nil {
		m.a.Journal.Warn("prêts : ménage", "erreur", err)
	}
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.a.Q.PretsFamille(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	auj, dehors, retards := repetition.CleJour(c.Maintenant()), 0, 0
	for _, x := range l {
		if x.RenduLe != "" {
			continue
		}
		dehors++
		if x.Retour != "" && x.Retour < auj {
			retards++
		}
	}
	switch {
	case retards > 0:
		return appli.Resume{Info: appli.Pluriel(retards, "retour en retard", "retours en retard"), Badge: retards}
	case dehors > 0:
		return appli.Resume{Info: appli.Pluriel(dehors, "objet en cours", "objets en cours")}
	}
	return appli.Resume{Info: "Prêtés, empruntés", Vide: len(l) == 0}
}

// titre : « À récupérer : Perceuse (Marc) », « À rendre : Échelle (Marc) ».
func titre(x donnees.Pret) string {
	if x.Emprunte == 1 {
		return "À rendre : " + x.Objet + " (" + x.Qui + ")"
	}
	return "À récupérer : " + x.Objet + " (" + x.Qui + ")"
}

func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.PretsRetours(ctx, donnees.PretsRetoursParams{FamilleID: f.ID, Du: repetition.CleJour(debut), Au: repetition.CleJour(fin)})
	if err != nil {
		return nil, err
	}
	var out []appli.Echeance
	for _, x := range l {
		if j, err := time.ParseInLocation(formatJour, x.Retour, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: titre(x), Emoji: "🤝", URL: "/prets", Module: mod})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherPrets(ctx, donnees.ChercherPretsParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		d := "prêté à " + x.Qui
		if x.Emprunte == 1 {
			d = "emprunté à " + x.Qui
		}
		y := m.enLigne(x, c)
		if y.Rendu != "" {
			d += ", " + y.Rendu
		} else {
			d += ", " + y.Depuis
		}
		out = append(out, appli.Resultat{Emoji: "🤝", Titre: x.Objet, Detail: d, URL: "/prets"})
	}
	return out, nil
}
