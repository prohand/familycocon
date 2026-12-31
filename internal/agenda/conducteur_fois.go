// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// « Qui emmène cette fois ? » : Paul emmène au judo tous les mardis, sauf
// celui-ci. Une ligne de evenements_conducteurs, repérée par la date
// d'origine de la fois. C'est à part de « Modifier cette fois seulement » :
// si l'heure de l'événement change ensuite, cette fois la suit, et une fois
// déplacée garde son conducteur.

// poserConducteurs : met le conducteur choisi pour une seule fois à la place
// de celui de l'événement.
func (m *Module) poserConducteurs(ctx context.Context, famille int64, lf []fois) error {
	var ids []int64
	vus := map[int64]bool{}
	for _, f := range lf {
		if f.jour != "" && !vus[f.evt.ID] {
			vus[f.evt.ID] = true
			ids = append(ids, f.evt.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var l []donnees.EvenementsConducteur
	var err error
	if len(ids) > idsMax {
		l, err = m.a.Q.ConducteursFamille(ctx, famille)
	} else {
		l, err = m.a.Q.ConducteursDesFois(ctx, ids)
	}
	if err != nil || len(l) == 0 {
		return err
	}
	type cle struct {
		evt  int64
		jour string
	}
	choisis := make(map[cle]sql.NullInt64, len(l))
	for _, x := range l {
		choisis[cle{x.EvenementID, x.Jour}] = x.ConducteurID
	}
	for i := range lf {
		if qui, ok := choisis[cle{lf[i].evt.ID, lf[i].jour}]; ok {
			lf[i].evt.ConducteurID, lf[i].autreConducteur = qui, true
		}
	}
	return nil
}

// habituel, personne : les deux choix du formulaire qui ne sont pas un parent.
const (
	habituel = ""
	personne = "0"
)

// choixConducteur : le choix actuel du formulaire « Qui emmène cette fois ? ».
type choixConducteur struct {
	Choisi string // habituel, personne, ou le numéro d'un parent
}

func (m *Module) lireConducteurFois(ctx context.Context, e donnees.Evenement, jour string) (*choixConducteur, error) {
	l, err := m.a.Q.ConducteursEvenement(ctx, e.ID)
	if err != nil {
		return nil, err
	}
	x := &choixConducteur{}
	for _, y := range l {
		if y.Jour == jour {
			x.Choisi = strconv.FormatInt(y.ConducteurID.Int64, 10) // 0 : personne
		}
	}
	return x, nil
}

// conducteurFois : « Qui emmène cette fois ? » enregistré.
func (m *Module) conducteurFois(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	e, err := m.evenement(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Événement introuvable.")
		return
	}
	if !modifiable(c, e) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créé) peut le modifier.")
		return
	}
	cle := r.PostFormValue("jour")
	origine, ok := foisDu(e, c.Lieu, cle)
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "L'événement n'a pas lieu ce jour-là.")
		return
	}
	// Déplacée : c'est sa nouvelle date qui compte pour tout le monde.
	exceptions, err := m.a.Q.ExceptionsEvenement(ctx, e.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	debut, titre := origine[0], e.Titre
	for _, x := range exceptions {
		if x.Jour != cle {
			continue
		}
		if x.Modifiee == 0 {
			m.a.Echec(w, r, http.StatusBadRequest, "L'événement n'a pas lieu ce jour-là.")
			return
		}
		debut = time.Unix(x.NouveauDebut, 0).In(c.Lieu)
		if x.NouveauTitre != "" {
			titre = x.NouveauTitre // titre de cette fois seulement
		}
	}
	deja, err := m.a.Q.ConducteursEvenement(ctx, e.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	avant, connu := e.ConducteurID, false
	for _, x := range deja {
		if x.Jour == cle {
			avant, connu = x.ConducteurID, true
		}
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var qui *donnees.Membre
	choix := r.PostFormValue("conducteur")
	if choix != habituel && choix != personne {
		grands := adultes(membres)
		i := slices.IndexFunc(grands, func(mb donnees.Membre) bool { return strconv.FormatInt(mb.ID, 10) == choix })
		if i < 0 {
			m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un parent.")
			return
		}
		qui = &grands[i]
	}
	apres := sql.NullInt64{}
	if qui != nil {
		apres = sql.NullInt64{Int64: qui.ID, Valid: true}
	}
	if choix == habituel || apres == e.ConducteurID {
		// Comme les autres fois : plus rien à retenir.
		apres = e.ConducteurID
		err = m.a.Q.RetirerConducteurFois(ctx, donnees.RetirerConducteurFoisParams{EvenementID: e.ID, Jour: cle})
	} else {
		if !connu && len(deja) >= exceptionsMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Trop de fois avec un autre conducteur pour cet événement.")
			return
		}
		err = m.a.Q.ChoisirConducteurFois(ctx, donnees.ChoisirConducteurFoisParams{EvenementID: e.ID, Jour: cle, ConducteurID: apres})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	jour := strings.ToLower(appli.DateLongue(debut))
	texte := "personne n'emmène"
	if mb := appli.MembresParID(membres)[apres.Int64]; apres.Valid && mb != nil {
		texte = mb.Nom + " emmène"
	}
	if apres == avant {
		m.a.Publier(c, mod, "")
	} else {
		// À l'ancien, au nouveau, et à ceux qu'on emmène.
		parts, err := m.participants(ctx, c, []int64{e.ID})
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		var pour []int64
		for _, x := range parts {
			pour = append(pour, x.MembreID)
		}
		for _, x := range []sql.NullInt64{avant, apres} {
			if x.Valid && len(pour) > 0 && !slices.Contains(pour, x.Int64) {
				pour = append(pour, x.Int64)
			}
		}
		o := Occurrence{Evt: e, Debut: debut, Jour: cle}
		m.a.PublierLien(c, mod, fmt.Sprintf("« %s » %s : %s 🚗", titre, jour, texte), o.Lien(), pour)
	}
	m.a.Flash(w, "« "+titre+" » "+jour+" : "+texte+" ✓")
	m.a.Rediriger(w, r, "/agenda?date="+repetition.CleJour(debut))
}

// demain : résumé du soir : les événements du lendemain. Un parent les a
// tous ; les autres, les leurs et ceux de toute la famille.
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]string, error) {
	occ, err := m.Occurrences(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, o := range sansPartis(occ) {
		pourMoi := len(o.Membres) == 0
		var noms []string
		for _, mb := range o.Membres {
			pourMoi = pourMoi || mb.ID == c.Membre.ID
			noms = append(noms, mb.Nom)
		}
		if !pourMoi && !c.EstParent() {
			continue
		}
		t := "🗓️ "
		if o.Evt.Journee == 0 && !o.Debut.Before(debut) { // commencé la veille : sans heure
			t += heureLongue(o.Debut) + " · "
		}
		t += o.Evt.Titre
		if len(noms) > 0 && (len(noms) > 1 || o.Membres[0].ID != c.Membre.ID) {
			t += " (" + strings.Join(noms, ", ") + ")"
		}
		if o.Conducteur != nil && o.Conducteur.ID == c.Membre.ID {
			t += " · 🚗 tu emmènes"
		} else if o.Conducteur != nil {
			t += " · 🚗 " + o.Conducteur.Nom
		}
		out = append(out, t)
	}
	abs, err := m.a.AbsencesDepuis(ctx, c.Famille.ID, repetition.CleJour(debut))
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, x := range absents(c, abs.Du(repetition.CleJour(debut)), appli.MembresParID(membres)) {
		if x.Membre.ID != c.Membre.ID {
			out = append(out, "🧳 "+x.Texte(debut))
		}
	}
	return out, nil
}
