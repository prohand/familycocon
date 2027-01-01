// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Tâches d'un projet (taches.projet_id) : sa page les montre, et on peut y en
// ajouter. Ce sont des tâches comme les autres, avec les mêmes droits ; seul
// un projet que le membre voit est proposé.

// BlocProjet : les tâches d'un projet, pour sa page.
type BlocProjet struct {
	AFaire    []ligneTache // en retard, du jour, puis celles d'un autre jour
	Faites    []ligneTache // faites aujourd'hui
	Anciennes []faiteProjet
}

// faiteProjet : une tâche « une fois » faite avant aujourd'hui.
type faiteProjet struct {
	Titre, Image, Quand string
	Privee              bool
	ParQui              *donnees.Membre
}

// NbFaites : combien de tâches faites sont montrées.
func (b *BlocProjet) NbFaites() int { return len(b.Faites) + len(b.Anciennes) }

// DuProjet : les tâches de ce projet que le membre voit (nil : module
// Tâches fermé). Le droit de voir le projet est vérifié par l'appelant.
func DuProjet(ctx context.Context, a *appli.App, c *appli.Contexte, projet int64) (*BlocProjet, error) {
	if !c.Voit(mod) {
		return nil, nil
	}
	m := &Module{a: a}
	lignes, parID, _, err := m.etat(ctx, c)
	if err != nil {
		return nil, err
	}
	cats, err := m.categories(ctx, c)
	if err != nil {
		return nil, err
	}
	catParents := map[int64]bool{}
	for _, x := range cats {
		catParents[x.ID] = x.Parents
	}
	b := &BlocProjet{}
	var autres []ligneTache
	for _, l := range lignes {
		if l.ProjetID.Int64 != projet {
			continue
		}
		l.Cachee = l.Privee == 0 && (l.Parents == 1 || catParents[l.CategorieID.Int64])
		switch {
		case l.Faite:
			b.Faites = append(b.Faites, l)
		case l.AFaire && !l.AVenir:
			b.AFaire = append(b.AFaire, l)
		default:
			autres = append(autres, l)
		}
	}
	trierAFaire(b.AFaire)
	for _, g := range grouperJours(autres, c.Maintenant()) {
		b.AFaire = append(b.AFaire, g.L...)
	}
	faites, err := a.Q.TachesFaitesProjet(ctx, donnees.TachesFaitesProjetParams{FamilleID: c.Famille.ID,
		ProjetID: sql.NullInt64{Int64: projet, Valid: true}, Depuis: debutDuJour(c), MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		return nil, err
	}
	for _, x := range faites {
		b.Anciennes = append(b.Anciennes, faiteProjet{Titre: x.Titre, Image: image(x.Emoji), Privee: x.Privee == 1,
			Quand: appli.DateCourte(c.Heure(x.FaitLe), c.Maintenant()), ParQui: parID[x.FaitPar.Int64]})
	}
	return b, nil
}

// OuvertesParProjet : le nombre de tâches pas faites de chaque projet, pour la
// liste des projets.
func OuvertesParProjet(ctx context.Context, a *appli.App, c *appli.Contexte) (map[int64]int64, error) {
	if !c.Voit(mod) {
		return nil, nil
	}
	l, err := a.Q.NombreTachesProjets(ctx, donnees.NombreTachesProjetsParams{FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int64, len(l))
	for _, x := range l {
		out[x.Projet] = x.Nombre
	}
	return out, nil
}

// projetVisible : le projet id, si ce membre le voit.
func (m *Module) projetVisible(ctx context.Context, c *appli.Contexte, id int64) (donnees.Projet, bool) {
	if id <= 0 || !c.Voit("projets") {
		return donnees.Projet{}, false
	}
	p, err := m.a.Q.ProjetParID(ctx, donnees.ProjetParIDParams{ID: id, FamilleID: c.Famille.ID})
	return p, err == nil && (p.PersoDe == 0 || p.PersoDe == c.Membre.ID)
}

// projetsProposes : les projets en cours que ce membre voit, et celui de la
// tâche même terminé.
func (m *Module) projetsProposes(ctx context.Context, c *appli.Contexte, actuel sql.NullInt64) ([]donnees.ProjetsFamilleRow, error) {
	if !c.Voit("projets") {
		return nil, nil
	}
	l, err := m.a.Q.ProjetsFamille(ctx, donnees.ProjetsFamilleParams{FamilleID: c.Famille.ID, Membre: c.Membre.ID})
	return slices.DeleteFunc(l, func(p donnees.ProjetsFamilleRow) bool { return p.TermineLe > 0 && p.ID != actuel.Int64 }), err
}

// lireProjet : le projet choisi. ancien reste quand le choix n'était pas
// montré, ou quand ce membre ne voit pas le projet de la tâche.
func (m *Module) lireProjet(r *http.Request, c *appli.Contexte, ancien sql.NullInt64) sql.NullInt64 {
	id, err := strconv.ParseInt(r.PostFormValue("projet"), 10, 64)
	if err != nil {
		return ancien
	}
	if id > 0 {
		if _, ok := m.projetVisible(r.Context(), c, id); ok {
			return sql.NullInt64{Int64: id, Valid: true}
		}
		return ancien
	}
	if _, ok := m.projetVisible(r.Context(), c, ancien.Int64); ancien.Valid && !ok {
		return ancien
	}
	return sql.NullInt64{}
}

// pourProjet : nouvelle tâche demandée depuis la page d'un projet
// (?projet=3). Projet privé : la tâche est proposée privée.
func (m *Module) pourProjet(r *http.Request, c *appli.Contexte, f *formTache) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("projet"), 10, 64)
	p, ok := m.projetVisible(r.Context(), c, id)
	if !ok {
		return
	}
	f.Tache.ProjetID, f.DepuisProjet = sql.NullInt64{Int64: p.ID, Valid: true}, p.ID
	if p.PersoDe != 0 {
		f.Tache.Privee = 1
	}
}

// depuisProjet : la demande vient de la page du projet de la tâche.
func depuisProjet(r *http.Request, projet sql.NullInt64) bool {
	return projet.Valid && r.PostFormValue("depuis") == "projet"
}

// retour : la page où revenir, celle du projet ou la liste des tâches.
func retour(r *http.Request, projet sql.NullInt64) string {
	if depuisProjet(r, projet) {
		return "/projets/" + strconv.FormatInt(projet.Int64, 10)
	}
	return "/taches"
}
