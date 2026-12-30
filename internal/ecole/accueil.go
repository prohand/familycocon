// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"context"
	"html/template"
	"slices"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Hors de la page : tuile, bloc de l'accueil, tableau de cuisine, résumé du
// soir. Rien de tout cela pendant les vacances et les jours fériés.

// ligneEleve : la journée d'un enfant.
type ligneEleve struct {
	Membre   donnees.Membre
	Horaires string // « 8 h 30 – 16 h 30 »
	Cours    []ligneCours
	Affaires []string // « maillot, bonnet (Piscine) »
	SacPret  bool
	Peut     bool // peut dire que le sac est prêt
}

type journee struct {
	Titre   string // « École », « École demain »
	Jour    string // 2026-12-24
	Lignes  []ligneEleve
	Devoirs []ligneDevoir // à rendre bientôt (accueil)
	Papiers []lignePapier // à rendre bientôt (accueil)
	Prenoms bool          // devoirs de plusieurs enfants : dire de qui
}

// jourDe : les enfants qui ont cours le jour j. seul : cet enfant-là (0 : tous).
func (p *planning) jourDe(j time.Time, seul int64) []ligneEleve {
	var out []ligneEleve
	for _, mb := range p.eleves {
		if seul != 0 && mb.ID != seul {
			continue
		}
		if l := p.du(mb.ID, j); len(l) > 0 {
			lg := enLignes(l)
			out = append(out, ligneEleve{Membre: mb, Horaires: horaires(l), Cours: lg, Affaires: affaires(lg)})
		}
	}
	return out
}

// presents : sans les enfants absents le jour j, ni ceux qui dorment chez
// l'autre parent le soir donné (leur sac se fait là-bas), comme rappelerSac.
// moi : l'enfant qui regarde (0 : personne en particulier). Chez l'autre
// parent, il va quand même à l'école : il garde ses propres cours.
func (m *Module) presents(ctx context.Context, famille, moi int64, l []ligneEleve, soir, jour string) ([]ligneEleve, error) {
	if len(l) == 0 {
		return l, nil
	}
	abs, err := m.a.AbsencesDepuis(ctx, famille, soir)
	if err != nil {
		return nil, err
	}
	// Une semaine de garde n'a pas de numéro (voir appli.AbsencesDepuis).
	vraies := slices.DeleteFunc(slices.Clone(abs), func(x donnees.Absence) bool { return x.ID == 0 })
	return slices.DeleteFunc(l, func(e ligneEleve) bool {
		if e.Membre.ID == moi {
			return vraies.Absent(moi, jour)
		}
		return abs.Absent(e.Membre.ID, jour) || abs.ChezAutre(e.Membre.ID, soir)
	}), nil
}

// fini : tous ces cours sont-ils passés à cette heure ?
func fini(l []ligneEleve, heure string) bool {
	for _, e := range l {
		for _, x := range e.Cours {
			if x.Fin > heure {
				return false
			}
		}
	}
	return true
}

// journee : les cours d'aujourd'hui ; quand ils sont finis (ou qu'il n'y en
// a pas), ceux de demain. Un enfant a les siens, un parent ceux de chacun.
func (m *Module) journee(ctx context.Context, c *appli.Contexte, p *planning, tous bool) (*journee, error) {
	if len(p.cours) == 0 {
		return nil, nil
	}
	seul := c.Membre.ID
	if tous || c.EstParent() {
		seul = 0
	}
	moi := c.Membre.ID
	if tous {
		moi = 0 // tableau de cuisine : ce qui se passe à la maison
	}
	maintenant := c.Maintenant()
	conges, err := m.conges(ctx, c, maintenant, 2)
	if err != nil {
		return nil, err
	}
	auj := repetition.CleJour(maintenant)
	if conges[auj] == "" {
		l, err := m.presents(ctx, c.Famille.ID, moi, p.jourDe(maintenant, seul), auj, auj)
		if err != nil {
			return nil, err
		}
		if !fini(l, maintenant.Format("15:04")) {
			return m.avecSacs(ctx, c, &journee{Titre: "École", Jour: auj, Lignes: l})
		}
	}
	// Midi : l'heure ne change pas le jour, même la nuit du changement d'heure.
	demain := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day()+1, 12, 0, 0, 0, c.Lieu)
	if jour := repetition.CleJour(demain); conges[jour] == "" {
		l, err := m.presents(ctx, c.Famille.ID, moi, p.jourDe(demain, seul), auj, jour)
		if err != nil {
			return nil, err
		}
		if len(l) > 0 {
			return m.avecSacs(ctx, c, &journee{Titre: "École demain", Jour: jour, Lignes: l})
		}
	}
	return nil, nil
}

// avecSacs : ajoute les sacs déjà prêts, et qui peut le dire.
func (m *Module) avecSacs(ctx context.Context, c *appli.Contexte, j *journee) (*journee, error) {
	for i := range j.Lignes {
		j.Lignes[i].Peut = modifiable(c, j.Lignes[i].Membre.ID)
	}
	return j, m.marquerSacs(ctx, c.Famille.ID, j.Jour, j.Lignes)
}

func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return "", err
	}
	j, err := m.journee(ctx, c, p, false)
	if err != nil {
		return "", err
	}
	devoirs, err := m.aRendre(ctx, c, p)
	if err != nil {
		return "", err
	}
	papiers, err := m.papiersBientot(ctx, c, p)
	if err != nil {
		return "", err
	}
	if j == nil {
		switch {
		case len(devoirs) > 0:
			j = &journee{Titre: "Devoirs"}
		case len(papiers) > 0:
			j = &journee{Titre: "Papiers à rendre"}
		default:
			return "", nil
		}
	}
	j.Devoirs, j.Papiers, j.Prenoms = devoirs, papiers, len(p.elevesVus(c)) > 1
	return m.a.RendreBloc("ecole/semaine", "accueil-ecole", c, j)
}

func (m *Module) blocTableau(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return "", err
	}
	j, err := m.journee(ctx, c, p, true)
	if err != nil || j == nil {
		return "", err
	}
	return m.a.RendreBloc("ecole/semaine", "tableau-ecole", c, j)
}

// resume : la tuile (« 8 h 30 – 16 h 30 », « 2 enfants ont cours »).
func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	p, err := m.charger(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	if len(p.cours) == 0 {
		return appli.Resume{Info: "Cours de la semaine", Vide: true}
	}
	auj := c.Maintenant()
	if conges, err := m.conges(ctx, c, auj, 1); err == nil && conges[repetition.CleJour(auj)] != "" {
		return appli.Resume{Info: conges[repetition.CleJour(auj)]}
	}
	seul := c.Membre.ID
	if c.EstParent() {
		seul = 0
	}
	l := p.jourDe(auj, seul)
	cours := len(l) > 0
	if l, err = m.presents(ctx, c.Famille.ID, c.Membre.ID, l, repetition.CleJour(auj), repetition.CleJour(auj)); err != nil {
		return appli.Resume{}
	}
	switch {
	case len(l) == 0 && cours: // il y a cours, mais personne n'est là
		return appli.Resume{Info: "Cours de la semaine"}
	case len(l) == 0:
		return appli.Resume{Info: "Pas cours aujourd'hui"}
	case len(l) > 1:
		return appli.Resume{Info: appli.Pluriel(len(l), "enfant a cours", "enfants ont cours")}
	case l[0].Membre.ID == c.Membre.ID:
		return appli.Resume{Info: l[0].Horaires}
	default:
		return appli.Resume{Info: l[0].Membre.Nom + " : " + l[0].Horaires}
	}
}

// demain : résumé du soir (« 🎒 Léa : 8 h 30 – 16 h 30 » pour un parent ;
// l'enfant a aussi le nom de ses cours, pour faire son sac), puis les
// devoirs et les papiers à rendre ce jour-là, pas encore faits.
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, _ time.Time) ([]string, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return nil, err
	}
	out, err := m.coursDemain(ctx, c, p, debut)
	if err != nil {
		return nil, err
	}
	jour := repetition.CleJour(debut)
	l, err := m.devoirs(ctx, c, p, debut)
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.Jour != jour || d.FaitLe > 0 {
			continue
		}
		t := "📚 "
		if d.MembreID != c.Membre.ID {
			t += d.Membre.Nom + " · "
		}
		out = append(out, t+d.Titre())
	}
	if c.EstParent() {
		return out, nil // les papiers sont déjà dans les échéances des parents
	}
	papiers, err := m.papiers(ctx, c, p)
	if err != nil {
		return nil, err
	}
	for _, x := range papiers {
		if x.Jour != jour || x.RenduLe > 0 {
			continue
		}
		t := "📝 À rendre : " + x.Quoi
		if x.MembreID != c.Membre.ID {
			t += " (" + x.Membre.Nom + ")"
		}
		out = append(out, t)
	}
	return out, nil
}

// coursDemain : les cours du lendemain, et ce qui manque dans le sac.
func (m *Module) coursDemain(ctx context.Context, c *appli.Contexte, p *planning, debut time.Time) ([]string, error) {
	if len(p.cours) == 0 {
		return nil, nil
	}
	conges, err := m.conges(ctx, c, debut, 1)
	if err != nil || conges[repetition.CleJour(debut)] != "" {
		return nil, err
	}
	seul := c.Membre.ID
	if c.EstParent() {
		seul = 0
	}
	l, err := m.presents(ctx, c.Famille.ID, c.Membre.ID, p.jourDe(debut, seul), repetition.CleJour(debut.AddDate(0, 0, -1)), repetition.CleJour(debut))
	if err != nil {
		return nil, err
	}
	if err := m.marquerSacs(ctx, c.Famille.ID, repetition.CleJour(debut), l); err != nil {
		return nil, err
	}
	var out []string
	for _, e := range l {
		sac := ""
		if len(e.Affaires) > 0 && !e.SacPret {
			sac = " · à prendre : " + strings.Join(e.Affaires, ", ")
		}
		if e.Membre.ID != c.Membre.ID {
			out = append(out, "🎒 "+e.Membre.Nom+" : "+e.Horaires+sac)
			continue
		}
		var noms []string
		vus := map[string]bool{}
		for _, x := range e.Cours {
			if !vus[x.Nom] {
				vus[x.Nom] = true
				noms = append(noms, x.Nom)
			}
		}
		out = append(out, "🎒 "+e.Horaires+" : "+strings.Join(noms, ", ")+sac)
	}
	return out, nil
}
