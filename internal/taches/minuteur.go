// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"net/http"
	"strconv"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Minuteur (/taches/minuteur) : 15 minutes de devoirs, 10 minutes de
// rangement… Tout se passe dans le navigateur (app.js, data-minuteur) : le
// serveur n'envoie que la page. ?tache=ID : la tâche à cocher à la fin.
func (m *Module) minuteur(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	var v struct {
		Tache  *donnees.Tache
		Fois   string // la fois montrée, renvoyée par « C'est fait »
		Durees []int
	}
	v.Durees = []int{5, 10, 15, 20, 30, 45}
	if id, err := strconv.ParseInt(r.URL.Query().Get("tache"), 10, 64); err == nil {
		t, err := m.a.Q.TacheParID(r.Context(), donnees.TacheParIDParams{ID: id, FamilleID: c.Famille.ID})
		if err == nil && m.visible(r.Context(), c, t) {
			p, err := m.passageDe(r.Context(), c, t)
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			v.Tache, v.Fois = &t, p.Cle
		}
	}
	m.a.Afficher(w, r, c, "taches/minuteur", "Minuteur", mod, v)
}
