// SPDX-License-Identifier: GPL-3.0-or-later

// Package sondages : « On mange quoi samedi ? », chacun vote d'un toucher.
//
// Toute la famille voit chaque sondage et qui a voté quoi ; chacun peut en
// créer. Celui qui l'a créé (ou un parent) le termine ou le supprime. Un
// sondage oublié se termine tout seul au bout de 30 jours.
package sondages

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

// Module : le module Sondages.
type Module struct {
	a       *appli.App
	accueil appli.MemoRequete[[]carte] // tuile et bloc de l'accueil
}

const mod = "sondages"

// Bornes.
const (
	sondagesMax = 100 // par famille : au-delà, les plus anciens partent
	choixMin    = 2
	choixMax    = 10
	questionMax = 120
	texteMax    = 60
	joursOuvert = 30 // ensuite, terminé tout seul
	accueilMax  = 3  // sondages montrés sur l'accueil
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /sondages", mod, appli.Membre, m.page)
	a.Route("GET /sondages/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /sondages/nouveau", mod, appli.Membre, m.nouveau)
	a.Route("POST /sondages", mod, appli.Membre, m.creer)
	a.Route("POST /sondages/{id}/voter", mod, appli.Membre, m.voter)
	a.Route("POST /sondages/{id}/terminer", mod, appli.Membre, m.terminer)
	a.Route("POST /sondages/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterMinute(m.menage)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 0, Rendre: m.blocAccueil})
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🗳️", Texte: "Un sondage", URL: "/sondages/nouveau"})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, _, membre int64) error {
		return q.SupprimerVotesMembre(ctx, membre)
	})
}

// choix : une réponse possible.
type choix struct {
	ID      int64
	Texte   string
	Votants []*donnees.Membre
	Mien    bool
	Tete    bool // le plus de voix (sondage terminé)
}

// carte : un sondage et ses votes.
type carte struct {
	donnees.Sondage
	Auteur     *donnees.Membre
	Choix      []choix
	NbVotants  int
	NbMembres  int
	AiVote     bool
	Clos       bool
	Modifiable bool
}

// gagnants : les choix qui ont le plus de voix (aucun si personne n'a voté).
func (k *carte) gagnants() []string {
	haut := 0
	for _, x := range k.Choix {
		haut = max(haut, len(x.Votants))
	}
	var out []string
	for _, x := range k.Choix {
		if haut > 0 && len(x.Votants) == haut {
			out = append(out, x.Texte)
		}
	}
	return out
}

// cartes : les sondages de la famille, les ouverts d'abord.
func (m *Module) cartes(ctx context.Context, c *appli.Contexte) ([]carte, error) {
	l, err := m.a.Q.SondagesFamille(ctx, c.Famille.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	lc, err := m.a.Q.ChoixSondages(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	votes, err := m.a.Q.VotesSondages(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	parSondage := map[int64][]choix{}
	for _, x := range lc {
		parSondage[x.SondageID] = append(parSondage[x.SondageID], choix{ID: x.ID, Texte: x.Texte})
	}
	votants := map[int64]map[int64]bool{} // sondage → membres qui ont voté
	for _, v := range votes {
		mb := parID[v.MembreID]
		if mb == nil {
			continue
		}
		lx := parSondage[v.SondageID]
		for i := range lx {
			if lx[i].ID == v.ChoixID {
				lx[i].Votants = append(lx[i].Votants, mb)
				lx[i].Mien = lx[i].Mien || mb.ID == c.Membre.ID
			}
		}
		if votants[v.SondageID] == nil {
			votants[v.SondageID] = map[int64]bool{}
		}
		votants[v.SondageID][mb.ID] = true
	}
	out := make([]carte, 0, len(l))
	for _, s := range l {
		k := carte{Sondage: s, Choix: parSondage[s.ID], NbVotants: len(votants[s.ID]), NbMembres: attendus(membres, votants[s.ID]), AiVote: votants[s.ID][c.Membre.ID],
			Clos: s.ClosLe > 0, Modifiable: appli.PeutModifier(c, s.CreePar.Int64, s.CreePar.Valid)}
		if s.CreePar.Valid {
			k.Auteur = parID[s.CreePar.Int64]
		}
		if k.Clos {
			for _, g := range k.gagnants() {
				for i := range k.Choix {
					k.Choix[i].Tete = k.Choix[i].Tete || k.Choix[i].Texte == g
				}
			}
		}
		out = append(out, k)
	}
	return out, nil
}

// attendus : ceux qui peuvent voter (pas un enfant à qui le module est
// caché), et ceux qui l'ont déjà fait.
func attendus(membres []donnees.Membre, votants map[int64]bool) (n int) {
	for _, mb := range membres {
		if votants[mb.ID] || !appli.ModulesCaches(mb)[mod] {
			n++
		}
	}
	return n
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.cartes(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "sondages/liste", "Sondages", mod, l)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !appli.EstFragment(r) {
		http.Redirect(w, r, "/sondages", http.StatusSeeOther)
		return
	}
	l, err := m.cartes(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "sondages/liste", "sondages", l)
}

func (m *Module) nouveau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.a.Afficher(w, r, c, "sondages/formulaire", "Nouveau sondage", mod, map[string]int{"QuestionMax": questionMax, "ChoixMax": choixMax})
}

// lireChoix : une réponse par ligne, sans les lignes vides ni les doubles.
func lireChoix(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(l), "-•*")), " ")
		if l != "" && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, l) }) {
			out = append(out, l)
		}
	}
	return out
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	question := strings.Join(strings.Fields(r.PostFormValue("question")), " ")
	if n := utf8.RuneCountInString(question); n < 1 || n > questionMax {
		m.a.Echec(w, r, http.StatusBadRequest, "La question doit faire entre 1 et 120 caractères.")
		return
	}
	reponses := lireChoix(r.PostFormValue("choix"))
	if len(reponses) < choixMin || len(reponses) > choixMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il faut entre 2 et 10 réponses différentes, une par ligne.")
		return
	}
	for _, x := range reponses {
		if utf8.RuneCountInString(x) > texteMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Une réponse est trop longue (60 caractères).")
			return
		}
	}
	plusieurs := int64(0)
	if r.PostFormValue("plusieurs") == "1" {
		plusieurs = 1
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		id, err := q.CreerSondage(ctx, donnees.CreerSondageParams{FamilleID: c.Famille.ID, Question: question, Plusieurs: plusieurs,
			CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
		if err != nil {
			return err
		}
		for _, x := range reponses {
			if err := q.CreerChoixSondage(ctx, donnees.CreerChoixSondageParams{SondageID: id, Texte: x}); err != nil {
				return err
			}
		}
		return q.SupprimerVieuxSondages(ctx, donnees.SupprimerVieuxSondagesParams{FamilleID: c.Famille.ID, Garder: sondagesMax})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, c.Membre.Nom+" demande : "+question+" 🗳️")
	m.a.Flash(w, "Sondage envoyé à la famille ✓")
	m.a.Rediriger(w, r, "/sondages")
}

// sondage : le sondage {id} de la famille. Répond s'il n'existe pas.
func (m *Module) sondage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Sondage, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	s, err := m.a.Q.SondageParID(r.Context(), donnees.SondageParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce sondage n'existe plus.")
		return s, false
	}
	return s, true
}

// carteDe : la carte de ce sondage, votes compris.
func (m *Module) carteDe(ctx context.Context, c *appli.Contexte, id int64) (*carte, error) {
	l, err := m.cartes(ctx, c)
	if err != nil {
		return nil, err
	}
	for i := range l {
		if l[i].ID == id {
			return &l[i], nil
		}
	}
	return nil, sql.ErrNoRows
}

// voter : un toucher vote, un autre retire son vote. Une seule réponse par
// membre, sauf si le sondage en accepte plusieurs.
func (m *Module) voter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	s, ok := m.sondage(w, r, c)
	if !ok {
		return
	}
	if s.ClosLe > 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Ce sondage est terminé.")
		return
	}
	avant, err := m.carteDe(ctx, c, s.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	id, _ := strconv.ParseInt(r.PostFormValue("choix"), 10, 64)
	if !slices.ContainsFunc(avant.Choix, func(x choix) bool { return x.ID == id }) {
		m.a.Echec(w, r, http.StatusBadRequest, "Réponse inconnue.")
		return
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.RetirerVote(ctx, donnees.RetirerVoteParams{ChoixID: id, MembreID: c.Membre.ID})
		if err != nil || n > 0 {
			return err // c'était son vote : retiré
		}
		if s.Plusieurs == 0 {
			if err := q.RetirerVotesSondage(ctx, donnees.RetirerVotesSondageParams{MembreID: c.Membre.ID, SondageID: s.ID}); err != nil {
				return err
			}
		}
		return q.Voter(ctx, donnees.VoterParams{ChoixID: id, MembreID: c.Membre.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	k, err := m.carteDe(ctx, c, s.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Le dernier vient de voter : celui qui a posé la question le sait (une
	// seule fois, même si un vote est retiré puis remis).
	avis := int64(0)
	if k.NbVotants == k.NbMembres && k.NbMembres > 1 && k.Auteur != nil && k.Auteur.ID != c.Membre.ID {
		if avis, err = m.a.Q.MarquerAvisSondage(ctx, donnees.MarquerAvisSondageParams{AvisLe: time.Now().Unix(), ID: s.ID, FamilleID: c.Famille.ID}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	}
	if avis == 1 {
		texte := "Tout le monde a voté : « " + s.Question + " »"
		// Plusieurs réponses : le dernier est peut-être encore en train de cocher.
		if s.Plusieurs == 0 {
			texte += " → " + strings.Join(k.gagnants(), ", ")
		}
		m.a.PublierPour(c, mod, texte+" 🗳️", []int64{k.Auteur.ID})
	} else {
		m.a.Publier(c, mod, "")
	}
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, "/sondages")
		return
	}
	m.a.Fragment(w, r, c, "sondages/liste", "carte-sondage", k)
}

func (m *Module) terminer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	s, ok := m.sondage(w, r, c)
	if !ok {
		return
	}
	if !appli.PeutModifier(c, s.CreePar.Int64, s.CreePar.Valid) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créé) peut terminer ce sondage.")
		return
	}
	n, err := m.a.Q.CloreSondage(ctx, donnees.CloreSondageParams{ClosLe: time.Now().Unix(), ID: s.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	k, err := m.carteDe(ctx, c, s.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if g := k.gagnants(); n > 0 && len(g) > 0 {
		m.a.Publier(c, mod, "« "+s.Question+" » : "+strings.Join(g, " et ")+" 🗳️")
	} else {
		m.a.Publier(c, mod, "")
	}
	m.a.Flash(w, "Sondage terminé ✓")
	m.a.Rediriger(w, r, "/sondages")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	s, ok := m.sondage(w, r, c)
	if !ok {
		return
	}
	if !appli.PeutModifier(c, s.CreePar.Int64, s.CreePar.Valid) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créé) peut supprimer ce sondage.")
		return
	}
	if err := m.a.Q.SupprimerSondage(r.Context(), donnees.SupprimerSondageParams{ID: s.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Sondage supprimé")
	m.a.Rediriger(w, r, "/sondages")
}

// menage : une fois par jour, les sondages oubliés se terminent.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if maintenant.Hour() != 3 || maintenant.Minute() != 0 {
		return
	}
	if err := m.a.Q.CloreVieuxSondages(ctx, donnees.CloreVieuxSondagesParams{Maintenant: maintenant.Unix(),
		Limite: maintenant.AddDate(0, 0, -joursOuvert).Unix()}); err != nil {
		m.a.Journal.Warn("sondages : ménage", "erreur", err)
	}
}

// aVoter : les sondages ouverts où ce membre n'a pas encore voté.
func (m *Module) aVoter(ctx context.Context, c *appli.Contexte) (l []carte, ouverts, total int, err error) {
	toutes, err := m.accueil.Lire(c, func() ([]carte, error) { return m.cartes(ctx, c) })
	for _, k := range toutes {
		if !k.Clos {
			ouverts++
			if !k.AiVote {
				l = append(l, k)
			}
		}
	}
	return l, ouverts, len(toutes), err
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, ouverts, total, err := m.aVoter(ctx, c)
	switch {
	case err != nil:
		return appli.Resume{}
	case len(l) > 0:
		return appli.Resume{Info: "À vous de voter", Badge: len(l)}
	case ouverts > 0:
		return appli.Resume{Info: appli.Pluriel(ouverts, "sondage en cours", "sondages en cours")}
	}
	return appli.Resume{Info: "Aucun en cours", Vide: total == 0}
}

// blocAccueil : les sondages où il reste à voter, en haut de l'accueil.
func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	l, _, _, err := m.aVoter(ctx, c)
	if err != nil || len(l) == 0 {
		return "", err
	}
	return m.a.RendreBloc("sondages/liste", "accueil-sondages", c, l[:min(len(l), accueilMax)])
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherSondages(ctx, donnees.ChercherSondagesParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, s := range l {
		x := appli.Resultat{Emoji: "🗳️", Titre: s.Question, URL: "/sondages#sondage-" + strconv.FormatInt(s.ID, 10)}
		if s.ClosLe > 0 {
			x.Detail = "terminé"
		}
		out = append(out, x)
	}
	return out, nil
}
