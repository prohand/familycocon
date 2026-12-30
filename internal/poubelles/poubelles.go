// SPDX-License-Identifier: GPL-3.0-or-later

// Package poubelles : quel bac sortir, et quel soir. Chaque bac a son jour,
// son rythme (semaines paires, le 1er mardi du mois…) et ce qui se passe un
// jour férié. Un rappel part la veille, tant que le bac n'est pas sorti.
//
// Droits : toute la famille voit et coche « sorti » ; les parents règlent.
package poubelles

import (
	"context"
	"database/sql"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Module : le module Poubelles.
type Module struct{ a *appli.App }

const mod = "poubelles"

const (
	bacsMax = 20 // par famille
	nomMax  = 40
	// joursVus : les collectes montrées sur la page.
	joursVus = 28
	// rappelDuree : un rappel manqué (serveur arrêté) part encore trois
	// heures après, jamais après minuit.
	rappelDuree = 3
	joursGardes = 60 // bacs sortis, en jours
)

// couleurs : les bacs proposés (les couleurs changent d'une commune à l'autre).
var couleurs = []struct{ Emoji, Nom string }{
	{"🟡", "jaune"}, {"🟢", "vert"}, {"⚫", "gris, noir"}, {"🟤", "marron"}, {"🔵", "bleu"}, {"🔴", "rouge"}, {"🌿", "déchets verts"}, {"🛋️", "encombrants"},
}

var jours = []string{"", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /poubelles", mod, appli.Membre, m.page)
	a.Route("GET /poubelles/nouveau", mod, appli.Parent, m.formulaire)
	a.Route("POST /poubelles", mod, appli.Parent, m.enregistrer)
	a.Route("GET /poubelles/{id}", mod, appli.Parent, m.formulaire)
	a.Route("POST /poubelles/{id}", mod, appli.Parent, m.enregistrer)
	a.Route("POST /poubelles/{id}/sorti", mod, appli.Membre, m.sorti)
	a.Route("POST /poubelles/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 1, Rendre: m.blocAccueil})
	a.AjouterCalendrier(mod, m.calendrier)
	a.AjouterDemain(mod, 4, m.demain)
	a.AjouterMinute(m.rappeler)
	a.AjouterMinute(m.menage)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🗑️", Texte: "Un bac à sortir", URL: "/poubelles/nouveau", Parents: true})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.LibererPoubelles(ctx, donnees.LibererPoubellesParams{FamilleID: famille, MembreID: sql.NullInt64{Int64: membre, Valid: true}})
	})
}

// passage : un bac, un jour de collecte.
type passage struct {
	donnees.Poubelle
	Collecte string // 2026-12-24
	Sorti    bool
	Par      string // qui l'a sorti
}

// jourCollecte : les bacs du même jour.
type jourCollecte struct {
	Quand    string // « Demain », « Jeudi 24 décembre »
	Ferie    string
	Passages []passage
	Cochable bool // aujourd'hui ou demain : on peut dire « sorti »
}

// passages : ceux de la famille, de du (compris) à au (exclu), triés.
func (m *Module) passages(ctx context.Context, c *appli.Contexte, du, au time.Time) ([]passage, error) {
	bacs, err := m.a.Q.PoubellesFamille(ctx, c.Famille.ID)
	if err != nil || len(bacs) == 0 {
		return nil, err
	}
	sorties, err := m.a.Q.SortiesPoubelles(ctx, donnees.SortiesPoubellesParams{FamilleID: c.Famille.ID, Depuis: cle(du)})
	if err != nil {
		return nil, err
	}
	noms := map[int64]string{}
	if len(sorties) > 0 {
		membres, err := m.a.Membres(ctx, c)
		if err != nil {
			return nil, err
		}
		for _, mb := range membres {
			noms[mb.ID] = mb.Nom
		}
	}
	var out []passage
	for _, p := range bacs {
		for _, j := range collectes(p, du, au, c.Famille.Feries) {
			x := passage{Poubelle: p, Collecte: j}
			if i := slices.IndexFunc(sorties, func(s donnees.SortiePoubelle) bool { return s.PoubelleID == p.ID && s.Jour == j }); i >= 0 {
				x.Sorti, x.Par = true, noms[sorties[i].MembreID.Int64]
			}
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b passage) int { return strings.Compare(a.Collecte, b.Collecte) })
	return out, nil
}

// parJour : regroupés par jour de collecte.
func parJour(l []passage, c *appli.Contexte) []jourCollecte {
	maintenant := c.Maintenant()
	demain := cle(maintenant.AddDate(0, 0, 1))
	var out []jourCollecte
	for i, x := range l {
		if i == 0 || l[i-1].Collecte != x.Collecte {
			j, _ := time.ParseInLocation(formatJour, x.Collecte, c.Lieu)
			out = append(out, jourCollecte{Quand: appli.Quand(j, maintenant), Cochable: x.Collecte <= demain})
		}
		d := &out[len(out)-1]
		d.Passages = append(d.Passages, x)
	}
	return out
}

// bac : un bac et son réglage, en clair.
type bac struct {
	donnees.Poubelle
	Rythme string // « jeudi, semaines paires »
	Rappel string // « rappel à 19 h la veille »
}

func enClair(p donnees.Poubelle) bac {
	b := bac{Poubelle: p, Rythme: jours[p.Jour]}
	switch p.Rythme {
	case semaine:
		b.Rythme = "chaque " + jours[p.Jour]
	case quinzaine:
		b.Rythme += ", une semaine sur deux"
	case "mois5":
		b.Rythme = "dernier " + jours[p.Jour] + " du mois"
	case "mois1", "mois2", "mois3", "mois4":
		b.Rythme = map[string]string{"mois1": "1er", "mois2": "2e", "mois3": "3e", "mois4": "4e"}[p.Rythme] + " " + jours[p.Jour] + " du mois"
	default:
		b.Rythme += ", semaines " + p.Rythme + "s"
	}
	if p.Rappel > 0 {
		b.Rappel = "rappel la veille à " + strconv.FormatInt(p.Rappel, 10) + " h"
	}
	return b
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	bacs, err := m.a.Q.PoubellesFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	maintenant := c.Maintenant()
	l, err := m.passages(ctx, c, maintenant, maintenant.AddDate(0, 0, joursVus))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := struct {
		Jours []jourCollecte
		Bacs  []bac
	}{Jours: parJour(l, c)}
	for _, p := range bacs {
		v.Bacs = append(v.Bacs, enClair(p))
	}
	m.a.Afficher(w, r, c, "poubelles/liste", "Poubelles", mod, v)
}

type formBac struct {
	Nouveau                   bool
	P                         donnees.Poubelle
	Couleurs, Rythmes, Feries any
	Jours                     []string
	Heures                    []int64
	Membres                   []donnees.Membre
	Semaine                   int
	Paire, SansFeries         bool
	NomMax                    int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	_, s := c.Maintenant().ISOWeek()
	f := formBac{Nouveau: r.PathValue("id") == "", Couleurs: couleurs, Rythmes: rythmes, Feries: choixFeries, Jours: jours[1:],
		Heures: []int64{17, 18, 19, 20, 21}, Membres: membres, Semaine: s, Paire: s%2 == 0, SansFeries: c.Famille.Feries == "", NomMax: nomMax}
	titre := "Un bac à sortir"
	if f.Nouveau {
		f.P = donnees.Poubelle{Emoji: couleurs[0].Emoji, Jour: 1, Rythme: semaine, Rappel: 19}
	} else {
		var ok bool
		if f.P, ok = m.bac(w, r, c); !ok {
			return
		}
		titre = f.P.Nom
	}
	m.a.Afficher(w, r, c, "poubelles/formulaire", titre, mod, f)
}

func (m *Module) bac(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Poubelle, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p, err := m.a.Q.PoubelleParID(r.Context(), donnees.PoubelleParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce bac n'existe plus.")
		return p, false
	}
	return p, true
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func lire(r *http.Request, membres []donnees.Membre) (p donnees.Poubelle, msg string) {
	p.Nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	p.Emoji, p.Rythme, p.Ferie = r.PostFormValue("emoji"), r.PostFormValue("rythme"), r.PostFormValue("ferie")
	p.Jour, _ = strconv.ParseInt(r.PostFormValue("jour"), 10, 64)
	p.Rappel, _ = strconv.ParseInt(r.PostFormValue("rappel"), 10, 64)
	id, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	p.MembreID = sql.NullInt64{Int64: id, Valid: id > 0}
	if n := utf8.RuneCountInString(p.Nom); n < 1 || n > nomMax {
		return p, "Le nom du bac doit faire entre 1 et 40 caractères."
	}
	connu := slices.ContainsFunc(couleurs, func(x struct{ Emoji, Nom string }) bool { return x.Emoji == p.Emoji }) &&
		slices.ContainsFunc(rythmes, func(x struct{ Cle, Nom string }) bool { return x.Cle == p.Rythme }) &&
		slices.ContainsFunc(choixFeries, func(x struct{ Cle, Nom string }) bool { return x.Cle == p.Ferie })
	if !connu || p.Jour < 1 || p.Jour > 7 || p.Rappel != 0 && (p.Rappel < 12 || p.Rappel > 22) {
		return p, "Choix invalide : rechargez la page."
	}
	if p.MembreID.Valid && !slices.ContainsFunc(membres, func(mb donnees.Membre) bool { return mb.ID == id }) {
		return p, "Choisissez un membre de la famille."
	}
	if p.Rythme == quinzaine {
		p.Depuis = r.PostFormValue("depuis")
		if d, err := time.Parse(formatJour, p.Depuis); err != nil || d.Year() < 2000 || d.Year() > 2100 {
			return p, "Une semaine sur deux : donnez la date d'une collecte."
		}
	}
	return p, ""
}

// enregistrer : un nouveau bac, ou un bac modifié.
func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	p, msg := lire(r, membres)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if r.PathValue("id") != "" {
		ancien, ok := m.bac(w, r, c)
		if !ok {
			return
		}
		err = m.a.Q.ModifierPoubelle(ctx, donnees.ModifierPoubelleParams{Nom: p.Nom, Emoji: p.Emoji, Jour: p.Jour, Rythme: p.Rythme, Depuis: p.Depuis,
			Ferie: p.Ferie, Rappel: p.Rappel, MembreID: p.MembreID, ID: ancien.ID, FamilleID: c.Famille.ID})
	} else {
		var n int64
		if n, err = m.a.Q.CompterPoubelles(ctx, c.Famille.ID); err == nil && n >= bacsMax {
			m.a.Echec(w, r, http.StatusBadRequest, "20 bacs au plus.")
			return
		}
		if err == nil {
			err = m.a.Q.CreerPoubelle(ctx, donnees.CreerPoubelleParams{FamilleID: c.Famille.ID, Nom: p.Nom, Emoji: p.Emoji, Jour: p.Jour, Rythme: p.Rythme,
				Depuis: p.Depuis, Ferie: p.Ferie, Rappel: p.Rappel, MembreID: p.MembreID, CreeLe: time.Now().Unix()})
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, p.Nom+" : enregistré ✓")
	m.a.Rediriger(w, r, "/poubelles")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.bac(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerPoubelle(r.Context(), donnees.SupprimerPoubelleParams{ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, p.Nom+" supprimé")
	m.a.Rediriger(w, r, "/poubelles")
}

// sorti : POST /poubelles/{id}/sorti (jour, sorti=1 ou 0).
func (m *Module) sorti(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.bac(w, r, c)
	if !ok {
		return
	}
	maintenant, jour := c.Maintenant(), r.PostFormValue("jour")
	if !slices.Contains(collectes(p, maintenant, maintenant.AddDate(0, 0, 2), c.Famille.Feries), jour) {
		m.a.Echec(w, r, http.StatusBadRequest, "Pas de collecte ce jour-là : rechargez la page.")
		return
	}
	var err error
	if r.PostFormValue("sorti") == "1" {
		err = m.a.Q.SortirPoubelle(ctx, donnees.SortirPoubelleParams{PoubelleID: p.ID, Jour: jour, MembreID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}})
	} else {
		err = m.a.Q.RentrerPoubelle(ctx, donnees.RentrerPoubelleParams{PoubelleID: p.ID, Jour: jour})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if r.PostFormValue("retour") == "accueil" {
		m.a.Rediriger(w, r, "/")
		return
	}
	m.a.Rediriger(w, r, "/poubelles")
}

// aSortir : les bacs du moment. Le matin (avant 11 h), ceux du jour ;
// ensuite, ceux de demain.
func (m *Module) aSortir(ctx context.Context, c *appli.Contexte) ([]passage, error) {
	j := c.Maintenant()
	if j.Hour() >= 11 {
		j = j.AddDate(0, 0, 1)
	}
	return m.passages(ctx, c, j, j.AddDate(0, 0, 1))
}

func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	l, err := m.aSortir(ctx, c)
	if err != nil || len(l) == 0 {
		return "", err
	}
	return m.a.RendreBloc("poubelles/liste", "accueil-poubelles", c, parJour(l, c)[0])
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	maintenant := c.Maintenant()
	l, err := m.passages(ctx, c, maintenant, maintenant.AddDate(0, 0, 100)) // bac du mois, sauf un jour férié : plus de deux mois
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Quel bac, quel soir", Vide: true}
	}
	j, _ := time.ParseInLocation(formatJour, l[0].Collecte, c.Lieu)
	return appli.Resume{Info: l[0].Nom + " : " + appli.Minuscule(appli.Quand(j, maintenant))}
}

func (m *Module) calendrier(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.ElementJour, error) {
	l, err := m.passages(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	var out []appli.ElementJour
	for _, x := range l {
		out = append(out, appli.ElementJour{Jour: x.Collecte, Emoji: x.Emoji, Titre: x.Nom, URL: "/poubelles", Faite: x.Sorti, Module: mod, PourParents: true})
	}
	return out, nil
}

// noms : « Bac jaune, verre » (ceux qui ne sont pas encore sortis).
func noms(l []passage) string {
	var out []string
	for _, x := range l {
		if !x.Sorti {
			out = append(out, x.Emoji+" "+x.Nom)
		}
	}
	return strings.Join(out, ", ")
}

// demain : résumé du soir.
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]string, error) {
	l, err := m.passages(ctx, c, debut, fin)
	if s := noms(l); err == nil && s != "" {
		return []string{"À sortir ce soir : " + s}, nil
	}
	return nil, err
}

// rappeler : chaque minute, les bacs dont l'heure du rappel est arrivée. Une
// seule petite lecture quand il n'y a rien à dire.
func (m *Module) rappeler(ctx context.Context, maintenant time.Time) {
	bacs, err := m.a.Q.PoubellesARappeler(ctx)
	if err != nil {
		m.a.Journal.Error("poubelles : rappels", "erreur", err)
		return
	}
	for len(bacs) > 0 {
		n := 1
		for n < len(bacs) && bacs[n].FamilleID == bacs[0].FamilleID {
			n++
		}
		if err := m.rappelerFamille(ctx, bacs[:n], maintenant); err != nil {
			m.a.Journal.Error("poubelles : rappels", "famille", bacs[0].FamilleID, "erreur", err)
		}
		bacs = bacs[n:]
	}
}

func (m *Module) rappelerFamille(ctx context.Context, bacs []donnees.Poubelle, maintenant time.Time) error {
	c, envois, err := m.aRappeler(ctx, bacs, maintenant)
	for qui, l := range envois {
		dest := []int64{qui}
		if qui == 0 {
			dest = m.a.Parents(ctx, c)
		}
		m.a.RappelerDepuis(ctx, c.Famille.ID, "rappels", mod, "À sortir ce soir : "+noms(l), "/poubelles", dest, appli.FinDeJour(maintenant.In(c.Lieu)))
	}
	return err
}

// aRappeler : qui prévenir (0 : les parents) et de quels bacs. Les bacs sont
// notés « rappelés ».
func (m *Module) aRappeler(ctx context.Context, bacs []donnees.Poubelle, maintenant time.Time) (*appli.Contexte, map[int64][]passage, error) {
	f, err := m.a.Q.FamilleParID(ctx, bacs[0].FamilleID)
	if err != nil {
		return nil, nil, err
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, f.ID)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(membres, func(mb donnees.Membre) bool { return mb.Role == appli.RoleParent })
	if i < 0 {
		return nil, nil, nil
	}
	c := m.a.NouveauContexte(membres[i], f, "", nil)
	if !c.Actif(mod) {
		return nil, nil, nil
	}
	ici := maintenant.In(c.Lieu)
	demain := ici.AddDate(0, 0, 1)
	jour := cle(demain)
	// Qui prévenir (0 : les parents) → ses bacs.
	pour := map[int64][]passage{}
	for _, p := range bacs {
		if h := int64(ici.Hour()); h < p.Rappel || h >= p.Rappel+rappelDuree || p.Rappele == jour ||
			len(collectes(p, demain, demain.AddDate(0, 0, 1), f.Feries)) == 0 {
			continue
		}
		pour[p.MembreID.Int64] = append(pour[p.MembreID.Int64], passage{Poubelle: p, Collecte: jour})
	}
	if len(pour) == 0 {
		return nil, nil, nil
	}
	sorties, err := m.a.Q.SortiesPoubelles(ctx, donnees.SortiesPoubellesParams{FamilleID: f.ID, Depuis: jour})
	if err != nil {
		return nil, nil, err
	}
	abs, err := m.a.AbsencesDepuis(ctx, f.ID, cle(ici))
	if err != nil {
		return nil, nil, err
	}
	envois := map[int64][]passage{}
	for qui, l := range pour {
		// Pas là ce soir, parti, ou module caché à cet enfant (il ne recevrait
		// rien) : les parents s'en occupent.
		if qui != 0 && (abs.Absent(qui, cle(ici)) || !slices.ContainsFunc(membres, func(mb donnees.Membre) bool { return mb.ID == qui && !appli.ModulesCaches(mb)[mod] })) {
			qui = 0
		}
		for _, x := range l {
			// Noté d'abord : jamais deux fois.
			if err := m.a.Q.PoubelleRappelee(ctx, donnees.PoubelleRappeleeParams{Rappele: jour, ID: x.ID}); err != nil {
				return c, envois, err
			}
			if !slices.ContainsFunc(sorties, func(s donnees.SortiePoubelle) bool { return s.PoubelleID == x.ID && s.Jour == jour }) {
				envois[qui] = append(envois[qui], x)
			}
		}
	}
	return c, envois, nil
}

// menage : une fois par jour, les vieilles sorties.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if maintenant.Hour() != 3 || maintenant.Minute() != 20 {
		return
	}
	if err := m.a.Q.OublierSorties(ctx, cle(maintenant.AddDate(0, 0, -joursGardes))); err != nil {
		m.a.Journal.Warn("poubelles : ménage", "erreur", err)
	}
}
