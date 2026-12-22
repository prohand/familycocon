// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Commentaires d'une tâche (« Il manque du produit ») : lus et écrits par
// tous ceux qui voient la tâche. Chacun retire les siens, un parent tous.
//
// Prévenus : ceux qui doivent la faire, celui qui l'a créée et ceux qui ont
// déjà commenté (tâche pour tout le monde : la famille), sans ceux qui ne
// voient plus la tâche.

const (
	commentairesMax   = 100 // par tâche
	commentaireLettre = 500
)

type commentaire struct {
	ID        int64
	Auteur    *donnees.Membre // nil : a quitté la famille
	Quand     string          // « Aujourd'hui à 18:42 »
	Texte     string
	Retirable bool
}

type vueCommentaires struct {
	Tache        donnees.Tache
	Commentaires []commentaire
	Max          int
}

func (m *Module) vueCommentaires(ctx context.Context, c *appli.Contexte, t donnees.Tache) (*vueCommentaires, error) {
	l, err := m.a.Q.CommentairesTache(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	v := &vueCommentaires{Tache: t, Max: commentaireLettre}
	for _, x := range l {
		h := c.Heure(x.CreeLe)
		quand := jourLisible(h, c.Maintenant())
		if quand != "Aujourd'hui" && quand != "Hier" {
			quand = appli.DateCourte(h, c.Maintenant())
		}
		v.Commentaires = append(v.Commentaires, commentaire{ID: x.ID, Auteur: parID[x.MembreID.Int64], Texte: x.Texte,
			Quand: quand + " à " + h.Format(formatHeure), Retirable: retirable(c, x)})
	}
	return v, nil
}

func retirable(c *appli.Contexte, x donnees.TachesCommentaire) bool {
	return c.EstParent() || (x.MembreID.Valid && x.MembreID.Int64 == c.Membre.ID)
}

// commentaires : la page des commentaires (ou la liste seule, pour htmx).
func (m *Module) commentaires(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	t, err := m.tache(r, c)
	if err != nil {
		if appli.EstFragment(r) {
			m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
			return
		}
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Tâche introuvable", "Cette tâche n'existe plus.")
		return
	}
	m.montrerCommentaires(w, r, c, t)
}

func (m *Module) montrerCommentaires(w http.ResponseWriter, r *http.Request, c *appli.Contexte, t donnees.Tache) {
	v, err := m.vueCommentaires(r.Context(), c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if appli.EstFragment(r) {
		m.a.Fragment(w, r, c, "taches/commentaires", "commentaires", v)
		return
	}
	m.a.Afficher(w, r, c, "taches/commentaires", t.Titre, mod, v)
}

func adresseCommentaires(t donnees.Tache) string {
	return "/taches/" + strconv.FormatInt(t.ID, 10) + "/commentaires"
}

func (m *Module) commenter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	texte := strings.TrimSpace(r.PostFormValue("texte"))
	if n := utf8.RuneCountInString(texte); n < 1 || n > commentaireLettre {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Un commentaire fait entre 1 et %d caractères.", commentaireLettre))
		return
	}
	avant, err := m.a.Q.CommentairesTache(ctx, t.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if len(avant) >= commentairesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d commentaires au plus : retirez les anciens.", commentairesMax))
		return
	}
	if err := m.a.Q.AjouterCommentaireTache(ctx, donnees.AjouterCommentaireTacheParams{TacheID: t.ID, MembreID: moi(c), Texte: texte, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if pour, tous := m.aPrevenir(ctx, c, t, avant); tous || len(pour) > 0 {
		court := []rune(strings.Join(strings.Fields(texte), " "))
		if len(court) > 80 {
			court = append(court[:79], '…')
		}
		m.annoncerLien(ctx, c, t, fmt.Sprintf("💬 %s · %s : %s", t.Titre, c.Membre.Nom, string(court)), adresseCommentaires(t), pour)
	} else {
		m.a.Publier(c, mod, "")
	}
	m.repondreCommentaires(w, r, c, t)
}

// aPrevenir : à qui annoncer le commentaire de ce membre (tous : la tâche est
// pour tout le monde, voir annoncer pour celles des parents).
func (m *Module) aPrevenir(ctx context.Context, c *appli.Contexte, t donnees.Tache, avant []donnees.TachesCommentaire) (pour []int64, tous bool) {
	if !t.AssigneA.Valid && t.Tour == "" && t.PourParents == 0 {
		return nil, true
	}
	parents := m.a.Parents(ctx, c)
	l := concernes(t)
	if t.PourParents == 1 {
		l = append(l, parents...)
	}
	cachee := m.cachee(ctx, t)
	for _, x := range avant {
		// Un enfant qui a commenté avant que la tâche soit cachée n'en
		// reçoit plus rien.
		if x.MembreID.Valid && (!cachee || slices.Contains(parents, x.MembreID.Int64)) {
			l = append(l, x.MembreID.Int64)
		}
	}
	for _, id := range l {
		if id != c.Membre.ID && !slices.Contains(pour, id) {
			pour = append(pour, id)
		}
	}
	return pour, false
}

func (m *Module) retirerCommentaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("commentaire"), 10, 64)
	x, err := m.a.Q.CommentaireTache(ctx, donnees.CommentaireTacheParams{ID: id, TacheID: t.ID})
	if errors.Is(err, sql.ErrNoRows) {
		m.a.Echec(w, r, http.StatusNotFound, "Ce commentaire n'existe plus.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if !retirable(c, x) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou son auteur) peut retirer ce commentaire.")
		return
	}
	if err := m.a.Q.SupprimerCommentaireTache(ctx, donnees.SupprimerCommentaireTacheParams{ID: x.ID, TacheID: t.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.repondreCommentaires(w, r, c, t)
}

// repondreCommentaires : la liste à jour (htmx), ou retour à la page.
func (m *Module) repondreCommentaires(w http.ResponseWriter, r *http.Request, c *appli.Contexte, t donnees.Tache) {
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, adresseCommentaires(t))
		return
	}
	m.montrerCommentaires(w, r, c, t)
}
