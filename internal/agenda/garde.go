// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Garde alternée : réglage et semaines échangées (page Absences). Le calcul
// est dans internal/appli/garde.go : les autres modules voient seulement des
// absences.
//
// Droits : un parent règle ; toute la famille voit.

const (
	chezMax         = 40
	semainesVues    = 10 // montrées sur la page
	semainesEchange = 60 // échangeables (un peu plus d'un an)
)

type semaineGarde struct {
	appli.SemaineGarde
	Cle   string
	Quand string // « Du 12 au 19 décembre »
}

type ligneGarde struct {
	Membre   *donnees.Membre
	Garde    *appli.Garde // nil : pas de garde alternée
	Jour     string       // jour du changement : « vendredi »
	Semaines []semaineGarde
	Ici      bool // à la maison en ce moment
}

// gardes : chaque enfant, avec ses prochaines semaines s'il est en garde
// alternée. Les autres ne servent qu'aux parents (pour la mettre en place).
func (m *Module) gardes(ctx context.Context, c *appli.Contexte, parID map[int64]*donnees.Membre) ([]ligneGarde, error) {
	l, err := m.a.Gardes(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	auj := repetition.CleJour(c.Maintenant())
	var out []ligneGarde
	for _, mb := range membres {
		i := slices.IndexFunc(l, func(g appli.Garde) bool { return g.MembreID == mb.ID })
		if i < 0 {
			if mb.Role == appli.RoleEnfant && c.EstParent() {
				out = append(out, ligneGarde{Membre: parID[mb.ID]})
			}
			continue
		}
		x := ligneGarde{Membre: parID[mb.ID], Garde: &l[i]}
		for _, s := range l[i].Semaines(auj, semainesVues) {
			x.Semaines = append(x.Semaines, semaineGarde{SemaineGarde: s, Cle: repetition.CleJour(s.Debut),
				Quand: appli.Periode(repetition.CleJour(s.Debut), repetition.CleJour(s.Debut.AddDate(0, 0, 7)), c.Maintenant())})
		}
		if len(x.Semaines) > 0 {
			x.Ici, x.Jour = x.Semaines[0].Ici, appli.JourFR(x.Semaines[0].Debut)
		}
		out = append(out, x)
	}
	return out, nil
}

// gardeChangee : la garde change l'agenda, les tâches, les menus et l'école.
func (m *Module) gardeChangee(w http.ResponseWriter, r *http.Request, c *appli.Contexte, texte string) {
	for _, x := range []string{mod, "taches", "menus", "ecole"} {
		m.a.Publier(c, x, "")
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, "/agenda/absences#garde")
}

func (m *Module) noterGarde(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	id, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	mb := appli.MembresParID(membres)[id]
	maintenant := c.Maintenant()
	debut, err := time.ParseInLocation("2006-01-02", r.PostFormValue("debut"), c.Lieu)
	chez := strings.Join(strings.Fields(r.PostFormValue("chez")), " ")
	l, err2 := m.a.Q.GardesFamille(ctx, c.Famille.ID)
	if err2 != nil {
		m.a.ErreurInterne(w, r, err2)
		return
	}
	// Déjà réglée à cette date (il y a peut-être plus d'un an) : seul le nom
	// change.
	i := slices.IndexFunc(l, func(g donnees.Garde) bool { return g.MembreID == id && g.Debut == r.PostFormValue("debut") })
	switch {
	case mb == nil || mb.Role != appli.RoleEnfant:
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un enfant de la famille.")
		return
	case err != nil || i < 0 && (debut.Before(maintenant.AddDate(-1, 0, 0)) || debut.After(maintenant.AddDate(1, 0, 0))):
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide (à moins d'un an d'aujourd'hui).")
		return
	case utf8.RuneCountInString(chez) > chezMax:
		m.a.Echec(w, r, http.StatusBadRequest, "Texte trop long (40 caractères).")
		return
	}
	p := donnees.NoterGardeParams{MembreID: id, FamilleID: c.Famille.ID, Debut: repetition.CleJour(debut), Depuis: repetition.CleJour(maintenant), Chez: chez}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Seul le nom change : les semaines échangées restent.
		if i >= 0 {
			p.Depuis = l[i].Depuis
		} else if err := q.OublierEchanges(ctx, id); err != nil {
			return err
		}
		return q.NoterGarde(ctx, p)
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.gardeChangee(w, r, c, "Garde de "+mb.Nom+" enregistrée ✓")
}

// echangerSemaine : à la maison au lieu de chez l'autre parent, ou le
// contraire (vacances, imprévu). Refait, il annule l'échange.
func (m *Module) echangerSemaine(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("membre"), 10, 64)
	l, err := m.a.Gardes(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	i := slices.IndexFunc(l, func(g appli.Garde) bool { return g.MembreID == id })
	if i < 0 {
		m.a.Echec(w, r, http.StatusNotFound, "Cette garde n'existe plus.")
		return
	}
	semaine := r.PostFormValue("semaine")
	k := slices.IndexFunc(l[i].Semaines(repetition.CleJour(c.Maintenant()), semainesEchange),
		func(s appli.SemaineGarde) bool { return repetition.CleJour(s.Debut) == semaine })
	if k < 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette semaine est passée ou n'existe pas : rechargez la page.")
		return
	}
	// L'état voulu est envoyé : deux parents qui touchent en même temps ne
	// s'annulent pas.
	if r.PostFormValue("echange") == "1" {
		err = m.a.Q.EchangerSemaine(ctx, donnees.EchangerSemaineParams{MembreID: id, Semaine: semaine})
	} else {
		_, err = m.a.Q.PasEchangerSemaine(ctx, donnees.PasEchangerSemaineParams{MembreID: id, Semaine: semaine})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.gardeChangee(w, r, c, "Semaine échangée ✓")
}

func (m *Module) supprimerGarde(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	id, _ := strconv.ParseInt(r.PathValue("membre"), 10, 64)
	if _, err := m.a.Q.SupprimerGarde(r.Context(), donnees.SupprimerGardeParams{MembreID: id, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.gardeChangee(w, r, c, "Garde alternée retirée")
}

// changements : les jours où un enfant arrive ou repart, de debut à fin
// (« À venir », rappel du matin, résumé du soir).
func (m *Module) changements(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Gardes(ctx, f.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, g := range l {
		mb := parID[g.MembreID]
		if mb == nil {
			continue
		}
		semaines := g.Semaines(repetition.CleJour(debut.AddDate(0, 0, -7)), int(fin.Sub(debut).Hours()/24/7)+3)
		for i := 1; i < len(semaines); i++ {
			s := semaines[i]
			cle := repetition.CleJour(s.Debut)
			if s.Ici == semaines[i-1].Ici || cle < max(du, g.Depuis) || cle >= au {
				continue
			}
			x := appli.Echeance{Jour: time.Date(s.Debut.Year(), s.Debut.Month(), s.Debut.Day(), 0, 0, 0, 0, debut.Location()),
				Titre: mb.Nom + " revient à la maison", Emoji: "🏡", URL: "/agenda/absences", Module: mod}
			if !s.Ici {
				x.Titre, x.Emoji = mb.Nom+" part "+g.Ou(), "🧳"
			}
			out = append(out, x)
		}
	}
	return out, nil
}
