// SPDX-License-Identifier: GPL-3.0-or-later

// Package colis : les colis attendus. Quoi, de quel magasin, où le retirer
// et avant quelle date. Rien n'est lu sur Internet : le lien de suivi est
// seulement gardé pour l'ouvrir d'un geste.
//
// Droits : toute la famille voit et ajoute. Un colis « surprise » (cadeau)
// n'est vu que par la personne qui l'a noté. Un enfant ne modifie que les
// siens.
package colis

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Colis.
type Module struct{ a *appli.App }

const mod = "colis"

const (
	colisMax    = 300 // par famille
	quoiMax     = 80
	deMax       = 60
	lieuMax     = 100
	codeMax     = 40
	lienMax     = 500
	joursGardes = 60 // un colis reçu, en jours
)

const formatJour = "2006-01-02"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /colis", mod, appli.Membre, m.page)
	a.Route("GET /colis/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /colis", mod, appli.Membre, m.enregistrer)
	a.Route("GET /colis/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /colis/{id}", mod, appli.Membre, m.enregistrer)
	a.Route("POST /colis/{id}/recu", mod, appli.Membre, m.recu)
	a.Route("POST /colis/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterDemain(mod, 6, m.demain)
	a.AjouterMinute(m.menage)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "📦", Texte: "Un colis attendu", URL: "/colis/nouveau"})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.SupprimerColisPrives(ctx, donnees.SupprimerColisPrivesParams{FamilleID: famille, CreePar: moi(membre)})
	})
}

func moi(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: true} }

// ligne : un colis et ses dates en clair.
type ligne struct {
	donnees.Colis
	Prevu    string // « demain »
	Limite   string // « avant samedi 26 décembre »
	Presse   bool   // à retirer aujourd'hui ou demain, ou trop tard
	Depasse  bool   // la date de retrait est passée
	RecuLe   string
	Modifier bool
}

func modifiable(c *appli.Contexte, x donnees.Colis) bool {
	return c.EstParent() || x.CreePar == moi(c.Membre.ID)
}

func habiller(c *appli.Contexte, x donnees.Colis) ligne {
	maintenant := c.Maintenant()
	clair := func(s string) string {
		j, err := time.ParseInLocation(formatJour, s, c.Lieu)
		if err != nil {
			return ""
		}
		return appli.Minuscule(appli.Quand(j, maintenant))
	}
	l := ligne{Colis: x, Prevu: clair(x.Prevu), Limite: clair(x.Limite), RecuLe: clair(x.RecuLe), Modifier: modifiable(c, x)}
	if x.Limite != "" && x.RecuLe == "" {
		l.Presse = x.Limite <= repetition.CleJour(maintenant.AddDate(0, 0, 1))
		l.Depasse = x.Limite < repetition.CleJour(maintenant)
	}
	return l
}

type vue struct {
	ARetirer, Attendus, Recus []ligne
}

func (m *Module) lire(ctx context.Context, c *appli.Contexte) (v vue, err error) {
	l, err := m.a.Q.ColisVisibles(ctx, donnees.ColisVisiblesParams{FamilleID: c.Famille.ID, Membre: moi(c.Membre.ID)})
	for _, x := range l {
		h := habiller(c, x)
		switch {
		case x.RecuLe != "":
			v.Recus = append(v.Recus, h)
		case x.Arrive == 1:
			v.ARetirer = append(v.ARetirer, h)
		default:
			v.Attendus = append(v.Attendus, h)
		}
	}
	return v, err
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.lire(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "colis/liste", "Colis", mod, v)
}

func (m *Module) un(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Colis, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.ColisParID(r.Context(), donnees.ColisParIDParams{ID: id, FamilleID: c.Famille.ID, Membre: moi(c.Membre.ID)})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce colis n'existe plus.")
		return x, false
	}
	return x, true
}

// leMien : comme un, mais seulement si ce membre peut le modifier.
func (m *Module) leMien(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Colis, bool) {
	x, ok := m.un(w, r, c)
	if ok && !modifiable(c, x) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent, ou la personne qui a noté ce colis, peut le modifier.")
		return x, false
	}
	return x, ok
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v := struct {
		Nouveau                                   bool
		X                                         ligne
		QuoiMax, DeMax, LieuMax, CodeMax, LienMax int
	}{r.PathValue("id") == "", ligne{Modifier: true}, quoiMax, deMax, lieuMax, codeMax, lienMax}
	titre := "Un colis attendu"
	if !v.Nouveau {
		x, ok := m.un(w, r, c)
		if !ok {
			return
		}
		v.X, titre = habiller(c, x), x.Quoi
	}
	m.a.Afficher(w, r, c, "colis/formulaire", titre, mod, v)
}

// lireChamps : le formulaire ; msg : ce qui ne va pas.
func lireChamps(r *http.Request) (x donnees.Colis, msg string) {
	propre := func(n string) string { return strings.Join(strings.Fields(r.PostFormValue(n)), " ") }
	x.Quoi, x.De, x.Lieu, x.Code = propre("quoi"), propre("de"), propre("lieu"), propre("code")
	x.Prevu, x.Limite, x.Lien = r.PostFormValue("prevu"), r.PostFormValue("limite"), strings.TrimSpace(r.PostFormValue("lien"))
	if r.PostFormValue("arrive") == "1" {
		x.Arrive = 1
	}
	if r.PostFormValue("prive") == "1" {
		x.Prive = 1
	}
	n := utf8.RuneCountInString
	switch {
	case x.Quoi == "" || n(x.Quoi) > quoiMax:
		return x, "Dites ce que c'est (80 caractères au plus)."
	case n(x.De) > deMax || n(x.Lieu) > lieuMax || n(x.Code) > codeMax:
		return x, "Texte trop long."
	case len(x.Lien) > lienMax:
		return x, "Lien trop long (500 caractères)."
	}
	for _, d := range []string{x.Prevu, x.Limite} {
		if j, err := time.Parse(formatJour, d); d != "" && (err != nil || j.Year() < 2000 || j.Year() > 2100) {
			return x, "Date invalide."
		}
	}
	if x.Lien != "" {
		// Seulement une adresse web : ni « javascript: », ni fichier.
		if u, err := url.Parse(x.Lien); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return x, "Lien invalide : il doit commencer par https://"
		}
	}
	return x, ""
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg := lireChamps(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var err error
	if r.PathValue("id") != "" {
		ancien, ok := m.leMien(w, r, c)
		if !ok {
			return
		}
		// Seule la personne qui l'a noté peut en faire une surprise : sinon
		// un parent le ferait disparaître de sa propre liste.
		if ancien.CreePar != moi(c.Membre.ID) {
			x.Prive = ancien.Prive
		}
		err = m.a.Q.ModifierColis(ctx, donnees.ModifierColisParams{Quoi: x.Quoi, De: x.De, Lieu: x.Lieu, Prevu: x.Prevu, Limite: x.Limite,
			Code: x.Code, Lien: x.Lien, Arrive: x.Arrive, Prive: x.Prive, ID: ancien.ID, FamilleID: c.Famille.ID})
	} else {
		var n int64
		if n, err = m.a.Q.CompterColis(ctx, c.Famille.ID); err == nil && n >= colisMax {
			m.a.Echec(w, r, http.StatusBadRequest, "300 colis au plus : supprimez les anciens.")
			return
		}
		if err == nil {
			err = m.a.Q.CreerColis(ctx, donnees.CreerColisParams{FamilleID: c.Famille.ID, Quoi: x.Quoi, De: x.De, Lieu: x.Lieu, Prevu: x.Prevu,
				Limite: x.Limite, Code: x.Code, Lien: x.Lien, Arrive: x.Arrive, Prive: x.Prive, CreePar: moi(c.Membre.ID), CreeLe: time.Now().Unix()})
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Colis enregistré ✓")
	m.a.Rediriger(w, r, "/colis")
}

// recu : POST /colis/{id}/recu (recu=1 ou 0). Tout le monde peut l'avoir
// reçu ou retiré.
func (m *Module) recu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	jour, texte := repetition.CleJour(c.Maintenant()), "📦 "+x.Quoi+" : reçu ✓"
	if r.PostFormValue("recu") != "1" {
		jour, texte = "", x.Quoi+" : de nouveau attendu"
	}
	if err := m.a.Q.RecevoirColis(r.Context(), donnees.RecevoirColisParams{RecuLe: jour, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, "/colis")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.leMien(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerColis(r.Context(), donnees.SupprimerColisParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Colis supprimé")
	m.a.Rediriger(w, r, "/colis")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	v, err := m.lire(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	if n := len(v.ARetirer); n > 0 {
		return appli.Resume{Info: appli.Pluriel(n, "colis à retirer", "colis à retirer"), Badge: n}
	}
	if n := len(v.Attendus); n > 0 {
		return appli.Resume{Info: appli.Pluriel(n, "colis attendu", "colis attendus")}
	}
	return appli.Resume{Info: "Rien en route", Vide: true}
}

// dates : les colis pas encore reçus dont une date tombe dans [debut, fin[.
// f reçoit le colis, la date et si c'est le dernier jour de retrait.
func (m *Module) dates(ctx context.Context, famille int64, debut, fin time.Time, f func(x donnees.Colis, jour string, limite bool)) error {
	l, err := m.a.Q.ColisDates(ctx, famille)
	if err != nil {
		return err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	for _, x := range l {
		if x.Limite >= du && x.Limite < au {
			f(x, x.Limite, true)
		}
		// Arrivé au point relais : la date de livraison ne compte plus.
		if x.Arrive == 0 && x.Prevu >= du && x.Prevu < au && x.Prevu != x.Limite {
			f(x, x.Prevu, false)
		}
	}
	return nil
}

func texte(x donnees.Colis, limite bool) string {
	if !limite {
		return "Colis prévu : " + x.Quoi
	}
	t := "Colis à retirer, dernier jour : " + x.Quoi
	if x.Lieu != "" {
		t += " (" + x.Lieu + ")"
	}
	return t
}

func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	var out []appli.Echeance
	err := m.dates(ctx, f.ID, debut, fin, func(x donnees.Colis, jour string, limite bool) {
		j, err := time.ParseInLocation(formatJour, jour, debut.Location())
		if err != nil {
			return
		}
		e := appli.Echeance{Jour: j, Emoji: "📦", Titre: texte(x, limite), URL: "/colis/" + strconv.FormatInt(x.ID, 10), Module: mod}
		if x.Prive == 1 {
			if !x.CreePar.Valid {
				return // surprise de quelqu'un qui n'est plus là
			}
			e.Pour = x.CreePar.Int64
		}
		out = append(out, e)
	})
	return out, err
}

// demain : le résumé du soir dit surtout le dernier jour pour retirer.
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]string, error) {
	var out []string
	err := m.dates(ctx, c.Famille.ID, debut, fin, func(x donnees.Colis, _ string, limite bool) {
		if x.Prive == 0 || x.CreePar == moi(c.Membre.ID) {
			out = append(out, "📦 "+texte(x, limite))
		}
	})
	return out, err
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherColis(ctx, donnees.ChercherColisParams{FamilleID: c.Famille.ID, Membre: moi(c.Membre.ID), Motif: q})
	var out []appli.Resultat
	for _, x := range l {
		detail := x.De
		if x.RecuLe != "" {
			detail = strings.TrimPrefix(detail+" · reçu", " · ")
		}
		out = append(out, appli.Resultat{Emoji: "📦", Titre: x.Quoi, Detail: detail, URL: "/colis/" + strconv.FormatInt(x.ID, 10)})
	}
	return out, err
}

// menage : une fois par jour, les colis reçus depuis longtemps.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if maintenant.Hour() != 3 || maintenant.Minute() != 25 {
		return
	}
	if err := m.a.Q.OublierColis(ctx, repetition.CleJour(maintenant.AddDate(0, 0, -joursGardes))); err != nil {
		m.a.Journal.Warn("colis : ménage", "erreur", err)
	}
}
