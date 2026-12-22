// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"encoding/base64"
	"net/http"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
)

// Le lien pour les autres familles : le tableau des prochains trajets, à
// lire sans compte. Jeton de 256 bits, un an au plus, coupé par un parent
// quand il veut. Aucun numéro de téléphone n'y est montré, ni la note.

func lienTel(t string) string { return contacts.LienTel(t) }

func (m *Module) urlLien(jeton string) string {
	u := *m.a.Config.URLPublique
	u.Path = "/trajets/" + jeton
	return u.String()
}

// lien : créer ou prolonger le lien d'un an (ouvrir=1), ou le couper.
func (m *Module) lien(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	jeton, fin, texte := "", "", "Lien coupé : il ne marche plus"
	if r.PostFormValue("ouvrir") == "1" {
		jeton, _ = appli.NouveauJeton()
		fin = c.Maintenant().AddDate(1, 0, 0).Format(formatJour)
		texte = "Lien prêt : envoyez-le aux autres familles"
	}
	if err := m.a.Q.LienCovoiturage(r.Context(), donnees.LienCovoiturageParams{Jeton: jeton, JetonFin: fin, ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(p.ID))
}

func (m *Module) pageLien(w http.ResponseWriter, r *http.Request) {
	// Jamais dans un moteur de recherche, jamais gardée, et l'adresse secrète
	// n'est donnée à aucun autre site.
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	perdu := func() {
		m.a.PageErreur(w, r, nil, http.StatusNotFound, "Ce lien ne marche plus", "Il est fini, ou il a été coupé. Demandez-en un nouveau.")
	}
	ctx, jeton := r.Context(), r.PathValue("jeton")
	if b, err := base64.RawURLEncoding.DecodeString(jeton); err != nil || len(b) != 32 {
		perdu()
		return
	}
	// La date de fin est vérifiée plus bas, à l'heure de la famille.
	x, err := m.a.Q.CovoiturageParJeton(ctx, jeton)
	if err != nil {
		perdu()
		return
	}
	f, err := m.a.Q.FamilleParID(ctx, x.FamilleID)
	if err != nil {
		perdu()
		return
	}
	c := m.a.NouveauContexte(donnees.Membre{FamilleID: f.ID}, f, "", nil)
	auj := minuit(c.Maintenant())
	if !c.Actif(mod) || x.JetonFin < auj.Format(formatJour) {
		perdu()
		return
	}
	l, err := m.plans(ctx, f.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, p := range l {
		if p.ID != x.ID {
			continue
		}
		fin := auj.AddDate(0, 0, joursVus)
		conges, err := m.conges(ctx, c, []plan{p}, fin)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		vue := m.a.NouvelleVue(w, r, nil, "Covoiturage", "")
		vue.Donnees = struct {
			Nom, Horaires string
			Jours         []jourTrajets
		}{p.Nom, p.horaires(), parJours(p.trajets(auj, fin, conges), c)}
		if err := m.a.Gabarits.Executer(w, http.StatusOK, "covoiturage/lien", "base.html", vue); err != nil {
			m.a.ErreurInterne(w, r, err)
		}
		return
	}
	perdu()
}
