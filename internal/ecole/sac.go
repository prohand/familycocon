// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Le sac de demain : un cours peut avoir des affaires à prendre (« Piscine
// → maillot, bonnet »). Montrées la veille sur l'accueil avec un bouton
// « Sac prêt », dans le résumé du soir, et rappelées à 18 h tant que le sac
// n'est pas prêt.

const (
	affairesMax = 120
	// heureSac : rappel de la veille ; rattrapé jusqu'à finSac si le
	// serveur était arrêté.
	heureSac = 18
	finSac   = 21
	// moduleRappels : l'interrupteur « Rappels » de Moi › Notifications.
	moduleRappels = "rappels"
)

// affaires : « maillot, bonnet (Piscine) », une ligne par cours qui en a.
func affaires(l []ligneCours) []string {
	var out []string
	for _, x := range l {
		if t := x.Affaires; t != "" {
			if t += " (" + x.Nom + ")"; !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// marquerSacs : les sacs déjà prêts pour ce jour.
func (m *Module) marquerSacs(ctx context.Context, famille int64, jour string, l []ligneEleve) error {
	if !slices.ContainsFunc(l, func(e ligneEleve) bool { return len(e.Affaires) > 0 }) {
		return nil // rien à prendre : pas de lecture
	}
	prets, err := m.a.Q.SacsPrets(ctx, donnees.SacsPretsParams{FamilleID: famille, Jour: jour})
	if err != nil {
		return err
	}
	for i := range l {
		l[i].SacPret = slices.Contains(prets, l[i].Membre.ID)
	}
	return nil
}

// sac : POST /ecole/sac (enfant, jour, pret=1 ou 0).
func (m *Module) sac(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	eleve, ok := m.eleve(w, r, c)
	if !ok {
		return
	}
	jour, auj := r.PostFormValue("jour"), c.Maintenant()
	if jour != repetition.CleJour(auj) && jour != repetition.CleJour(auj.AddDate(0, 0, 1)) {
		m.a.Echec(w, r, http.StatusBadRequest, "Ce jour est passé : rechargez la page.")
		return
	}
	var err error
	if r.PostFormValue("pret") == "1" {
		err = m.a.Q.SacPret(ctx, donnees.SacPretParams{MembreID: eleve, Jour: jour, FamilleID: c.Famille.ID})
	} else {
		err = m.a.Q.SacPasPret(ctx, donnees.SacPasPretParams{MembreID: eleve, Jour: jour, FamilleID: c.Famille.ID})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Rediriger(w, r, retourDe(r, adresse(eleve)))
}

// rappelerSacs : à 18 h (heure de la famille), les affaires du lendemain des
// sacs pas encore prêts, à l'enfant et à ses parents.
func (m *Module) rappelerSacs(ctx context.Context, maintenant time.Time) {
	familles, err := m.a.Q.FamillesAffaires(ctx)
	if err != nil {
		m.a.Journal.Error("sac de demain", "erreur", err)
		return
	}
	for _, id := range familles {
		if err := m.rappelerSac(ctx, id, maintenant); err != nil {
			m.a.Journal.Error("sac de demain", "famille", id, "erreur", err)
		}
	}
}

// soirDe : le contexte d'un parent de cette famille s'il est entre 18 h et
// 21 h chez elle et que ce rappel (cle) n'est pas encore parti ce soir ; nil
// sinon. Le soir est noté d'abord : jamais deux fois.
func (m *Module) soirDe(ctx context.Context, famille int64, cle string, maintenant time.Time) (*appli.Contexte, error) {
	f, err := m.a.Q.FamilleParID(ctx, famille)
	if err != nil {
		return nil, err
	}
	lieu, err := time.LoadLocation(f.Fuseau)
	if err != nil {
		lieu = time.UTC
	}
	ici := maintenant.In(lieu)
	if ici.Hour() < heureSac || ici.Hour() >= finSac {
		return nil, nil // presque toujours : une seule petite lecture par minute
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, famille)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(membres, func(mb donnees.Membre) bool { return mb.Role == appli.RoleParent })
	if i < 0 {
		return nil, nil
	}
	c := m.a.NouveauContexte(membres[i], f, "", nil) // avec les droits d'un parent
	if !c.Actif(mod) {
		return nil, nil
	}
	cle += strconv.FormatInt(famille, 10)
	auj := repetition.CleJour(ici)
	if deja, err := m.a.Q.LireServeur(ctx, cle); err == nil && string(deja) == auj {
		return nil, nil
	}
	if err := m.a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cle, Valeur: []byte(auj)}); err != nil {
		return nil, err
	}
	return c, nil
}

func (m *Module) rappelerSac(ctx context.Context, famille int64, maintenant time.Time) error {
	c, err := m.soirDe(ctx, famille, "sac:", maintenant)
	if err != nil || c == nil {
		return err
	}
	ici := maintenant.In(c.Lieu)
	auj := repetition.CleJour(ici)
	demain := time.Date(ici.Year(), ici.Month(), ici.Day()+1, 12, 0, 0, 0, c.Lieu)
	jour := repetition.CleJour(demain)
	conges, err := m.conges(ctx, c, demain, 1)
	if err != nil || conges[jour] != "" {
		return err
	}
	p, err := m.charger(ctx, c)
	if err != nil {
		return err
	}
	l := p.jourDe(demain, 0)
	if err := m.marquerSacs(ctx, famille, jour, l); err != nil {
		return err
	}
	abs, err := m.a.AbsencesDepuis(ctx, famille, auj)
	if err != nil {
		return err
	}
	parents := m.a.Parents(ctx, c)
	for _, e := range l {
		// Chez l'autre parent ce soir : le sac se fait là-bas.
		if len(e.Affaires) == 0 || e.SacPret || abs.Absent(e.Membre.ID, jour) || abs.ChezAutre(e.Membre.ID, auj) {
			continue
		}
		texte := strings.Join(e.Affaires, ", ")
		m.a.RappelerDepuis(ctx, famille, moduleRappels, mod, "🎒 Pour demain : "+texte, "/ecole", []int64{e.Membre.ID}, appli.FinDeJour(ici))
		if autres := slices.DeleteFunc(slices.Clone(parents), func(id int64) bool { return id == e.Membre.ID }); len(autres) > 0 {
			m.a.RappelerDepuis(ctx, famille, moduleRappels, mod, "🎒 "+e.Membre.Nom+", pour demain : "+texte, adresse(e.Membre.ID), autres, appli.FinDeJour(ici))
		}
	}
	return nil
}
