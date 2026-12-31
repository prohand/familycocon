// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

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
	"familycocon/internal/repetition"
	"familycocon/internal/taches"
)

// renvoyer : après une action, le bloc de la page (htmx) ou la page.
func (m *Module) renvoyer(w http.ResponseWriter, r *http.Request, c *appli.Contexte, enfant int64) {
	if !appli.EstFragment(r) {
		if c.EstParent() && enfant != 0 {
			http.Redirect(w, r, fmt.Sprintf("/enfants/enfant/%d", enfant), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/enfants", http.StatusSeeOther)
		return
	}
	// La page d'où vient la requête dit quel bloc renvoyer.
	if strings.Contains(r.Header.Get("HX-Current-URL"), "/enfants/enfant/") && enfant != 0 {
		e, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: enfant, FamilleID: c.Famille.ID})
		if err == nil {
			v, err := m.vueEnfant(r.Context(), c, e)
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			m.a.Fragment(w, r, c, "enfants/espace", "espace", v)
			return
		}
	}
	m.contenu(w, r, c)
}

func (m *Module) mission(r *http.Request, c *appli.Contexte) (donnees.Mission, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Mission{}, sql.ErrNoRows
	}
	return m.a.Q.MissionParID(r.Context(), donnees.MissionParIDParams{ID: id, FamilleID: c.Famille.ID})
}

// autreFois : la page montrait une autre fois que celle d'aujourd'hui (restée
// ouverte après minuit) : les étoiles compteraient pour le mauvais jour.
func (m *Module) autreFois(w http.ResponseWriter, r *http.Request, cle string) bool {
	x := r.PostFormValue("fois")
	if x == "" || x == cle {
		return false
	}
	m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : recharge-la.")
	return true
}

// faire : l'enfant coche sa mission (elle attend la validation d'un parent,
// sauf si elle est « Pas besoin de vérifier » : validée tout de suite).
func (m *Module) faire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	if mi.EnfantID != c.Membre.ID {
		m.a.Echec(w, r, http.StatusForbidden, "Ce n'est pas ta mission 🙂")
		return
	}
	cle, due := repetition.Lire(mi.Repetition).Occurrence(c.Maintenant())
	if m.autreFois(w, r, cle) {
		return
	}
	if !due {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette mission n'est pas pour aujourd'hui.")
		return
	}
	n, err := m.a.Q.CocherMission(r.Context(), donnees.CocherMissionParams{MissionID: mi.ID, FamilleID: c.Famille.ID, Occurrence: cle,
		Etoiles: mi.Etoiles, CocheLe: time.Now().Unix()})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Déjà cochée ou déjà validée (double envoi) : rien n'a changé, les
	// parents ne sont pas notifiés une seconde fois.
	switch {
	case n > 0 && mi.SansVerification == 1:
		// « Pas besoin de vérifier » : validée tout de suite (en SQL), les
		// étoiles sont gagnées ; les parents l'apprennent.
		m.a.PublierPour(c, mod, fmt.Sprintf("%s a fini « %s » %s : +%d ⭐", c.Membre.Nom, mi.Titre, mi.Emoji, mi.Etoiles), m.a.Parents(r.Context(), c))
		appli.Notifier(w, fmt.Sprintf("Bravo ! +%d ⭐", mi.Etoiles), false)
	case n > 0:
		// « À valider » : pour les parents seulement.
		m.a.PublierPour(c, mod, fmt.Sprintf("%s a fini « %s » %s : à valider", c.Membre.Nom, mi.Titre, mi.Emoji), m.a.Parents(r.Context(), c))
		appli.Notifier(w, "Super ! Un parent va vérifier 👀", false)
	}
	m.renvoyer(w, r, c, mi.EnfantID)
}

// annuler : l'enfant décoche une mission pas encore validée.
func (m *Module) annuler(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	if mi.EnfantID != c.Membre.ID && !c.EstParent() {
		m.a.Echec(w, r, http.StatusForbidden, "Ce n'est pas ta mission 🙂")
		return
	}
	cle, _ := repetition.Lire(mi.Repetition).Occurrence(c.Maintenant())
	if err := m.a.Q.AnnulerCoche(r.Context(), donnees.AnnulerCocheParams{MissionID: mi.ID, Occurrence: cle, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.renvoyer(w, r, c, mi.EnfantID)
}

// validerDirect : un parent valide une mission du jour sans attendre que
// l'enfant la coche (il l'a vue faite) : les étoiles sont gagnées tout de
// suite, comme une mission validée.
func (m *Module) validerDirect(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	cle, due := repetition.Lire(mi.Repetition).Occurrence(c.Maintenant())
	if m.autreFois(w, r, cle) {
		return
	}
	if !due {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette mission n'est pas pour aujourd'hui.")
		return
	}
	n, err := m.a.Q.ValiderDirectement(ctx, donnees.ValiderDirectementParams{Occurrence: cle, Le: time.Now().Unix(),
		Par: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, MissionID: mi.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// n = 0 : déjà validée (double envoi) ou marquée « pas faite » : la
	// page rechargée montre le bon état.
	if n > 0 {
		enfant := m.nomEnfant(r, c, mi.EnfantID)
		m.a.PublierPour(c, mod, fmt.Sprintf("Bravo %s ! +%d ⭐ pour « %s »", enfant, mi.Etoiles, mi.Titre), append(m.a.Parents(ctx, c), mi.EnfantID))
		appli.Notifier(w, fmt.Sprintf("+%d ⭐ pour %s", mi.Etoiles, enfant), false)
	}
	m.renvoyer(w, r, c, mi.EnfantID)
}

// pasFaite : un parent marque « pas faite » une mission du jour que
// l'enfant n'a pas faite : des étoiles lui sont retirées (par défaut, celles
// que la mission rapporte). Le solde ne passe jamais sous zéro : s'il manque
// des étoiles, on retire ce qu'il reste. Une seule fois par période.
func (m *Module) pasFaite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	cle, due := repetition.Lire(mi.Repetition).Occurrence(c.Maintenant())
	if m.autreFois(w, r, cle) {
		return
	}
	if !due {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette mission n'est pas pour aujourd'hui.")
		return
	}
	// Nombre d'étoiles à retirer : celles de la mission si rien n'est donné.
	n := mi.Etoiles
	if v := strings.TrimSpace(r.PostFormValue("etoiles")); v != "" {
		n, err = strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 || n > bonusMax {
			m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("De 1 à %d étoiles.", bonusMax))
			return
		}
	}
	enfant := m.nomEnfant(r, c, mi.EnfantID)
	// Solde lu et retrait écrit dans une transaction : deux retraits en même
	// temps ne font pas passer le solde sous zéro.
	retirees, fait, plusRien := int64(0), int64(0), false
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Déjà marquée (double clic, autre parent) : rien à faire, même s'il ne
		// reste plus d'étoile.
		occurrence := sql.NullString{String: cle, Valid: true}
		marquees, err := q.PasFaitesOccurrences(ctx, donnees.PasFaitesOccurrencesParams{FamilleID: c.Famille.ID, Occurrences: []sql.NullString{occurrence}})
		if err != nil {
			return err
		}
		for _, x := range marquees {
			if x.MissionID.Int64 == mi.ID {
				return nil
			}
		}
		g, err := q.EtoilesGagnees(ctx, mi.EnfantID)
		if err != nil {
			return err
		}
		e, err := q.EtoilesEchangees(ctx, mi.EnfantID)
		if err != nil {
			return err
		}
		b, err := q.EtoilesBonus(ctx, mi.EnfantID)
		if err != nil {
			return err
		}
		retirees = min(n, g+b-e.Depensees-e.Reservees)
		if retirees <= 0 {
			plusRien = true
			return nil
		}
		fait, err = q.MarquerPasFaite(ctx, donnees.MarquerPasFaiteParams{
			Etoiles: -retirees, Motif: "Pas faite : " + mi.Titre, Par: sql.NullInt64{Int64: c.Membre.ID, Valid: true},
			Le: time.Now().Unix(), Occurrence: occurrence, MissionID: mi.ID, FamilleID: c.Famille.ID,
		})
		return err
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if plusRien {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%s n'a pas d'étoile à retirer.", enfant))
		return
	}
	// fait = 0 : déjà marquée, ou cochée / validée entre-temps : la page
	// rechargée montre le bon état.
	if fait > 0 {
		m.a.PublierPour(c, mod, fmt.Sprintf("%s : « %s » %s pas faite : −%d ⭐", enfant, mi.Titre, mi.Emoji, retirees), append(m.a.Parents(ctx, c), mi.EnfantID))
		texte := fmt.Sprintf("−%d ⭐ pour %s", retirees, enfant)
		if retirees < n {
			texte += fmt.Sprintf(" (il n'en restait que %d)", retirees)
		}
		appli.Notifier(w, texte, false)
	}
	m.renvoyer(w, r, c, mi.EnfantID)
}

// annulerPasFaite : le parent s'est trompé, les étoiles sont rendues.
func (m *Module) annulerPasFaite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	cle, _ := repetition.Lire(mi.Repetition).Occurrence(c.Maintenant())
	n, err := m.a.Q.AnnulerPasFaite(r.Context(), donnees.AnnulerPasFaiteParams{MissionID: sql.NullInt64{Int64: mi.ID, Valid: true},
		Occurrence: sql.NullString{String: cle, Valid: true}, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n > 0 {
		m.a.PublierPour(c, mod, fmt.Sprintf("%s : étoiles rendues pour « %s » %s", m.nomEnfant(r, c, mi.EnfantID), mi.Titre, mi.Emoji), append(m.a.Parents(r.Context(), c), mi.EnfantID))
		appli.Notifier(w, "Étoiles rendues", false)
	}
	m.renvoyer(w, r, c, mi.EnfantID)
}

// decider : un parent valide (les étoiles sont gagnées) ou refuse.
func (m *Module) decider(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	f, err := m.a.Q.FaiteMissionParID(ctx, donnees.FaiteMissionParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	// Le bouton vise aussi la mission affichée : une coche annulée puis
	// remplacée par celle d'une autre mission peut reprendre le même numéro.
	if mission, err := strconv.ParseInt(r.FormValue("mission"), 10, 64); err != nil || mission != f.MissionID {
		m.a.Echec(w, r, http.StatusConflict, "Cette mission a changé : regardez de nouveau la liste.")
		return
	}
	etat := map[string]string{"valider": Validee, "refuser": Refusee}[r.PathValue("decision")]
	if etat == "" {
		m.a.Echec(w, r, http.StatusNotFound, "Décision inconnue.")
		return
	}
	n, err := m.a.Q.DeciderMission(ctx, donnees.DeciderMissionParams{
		Etat: etat, DecidePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, DecideLe: sql.NullInt64{Int64: time.Now().Unix(), Valid: true}, ID: f.ID, FamilleID: c.Famille.ID,
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n > 0 {
		enfant := m.nomEnfant(r, c, f.EnfantID)
		pour := append(m.a.Parents(ctx, c), f.EnfantID) // l'enfant et les parents
		if etat == Validee {
			m.a.PublierPour(c, mod, fmt.Sprintf("Bravo %s ! +%d ⭐ pour « %s »", enfant, f.Etoiles, f.Titre), pour)
			appli.Notifier(w, fmt.Sprintf("+%d ⭐ pour %s", f.Etoiles, enfant), false)
		} else {
			m.a.PublierPour(c, mod, fmt.Sprintf("%s : « %s » est à refaire 💪", enfant, f.Titre), pour)
			appli.Notifier(w, "Mission à refaire", false)
		}
	}
	m.renvoyer(w, r, c, f.EnfantID)
}

// toutValider : un parent valide d'un coup les missions en attente qu'il a
// vues (champs « id » : « coche-mission » de chaque coche affichée). Une
// mission cochée après l'affichage attend sa propre validation.
func (m *Module) toutValider(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	vues := map[string]bool{}
	_ = r.ParseForm() // formulaire illisible : aucun id, rien n'est validé
	for _, v := range r.PostForm["id"] {
		vues[v] = true
	}
	n, etoiles := 0, int64(0)
	parEnfant := map[int64]int64{}
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, etoiles = 0, 0
		clear(parEnfant)
		missions, err := q.MissionsEnAttente(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		for _, mi := range missions {
			if !vues[fmt.Sprintf("%d-%d", mi.ID, mi.MissionID)] {
				continue
			}
			k, err := q.DeciderMission(ctx, donnees.DeciderMissionParams{Etat: Validee, DecidePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true},
				DecideLe: sql.NullInt64{Int64: time.Now().Unix(), Valid: true}, ID: mi.ID, FamilleID: c.Famille.ID})
			if err != nil {
				return err
			}
			if k > 0 {
				n++
				etoiles += mi.Etoiles
				parEnfant[mi.EnfantID] += mi.Etoiles
			}
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Chaque enfant apprend ce qu'il a gagné (les parents aussi).
	parents := m.a.Parents(ctx, c)
	for enfant, e := range parEnfant {
		m.a.PublierPour(c, mod, fmt.Sprintf("Bravo %s ! +%d ⭐", m.nomEnfant(r, c, enfant), e), append(slices.Clone(parents), enfant))
	}
	if n == 0 {
		m.a.Publier(c, mod, "")
	}
	appli.Notifier(w, fmt.Sprintf("%s validées (+%d ⭐)", appli.Pluriel(n, "mission", "missions"), etoiles), false)
	m.renvoyer(w, r, c, 0)
}

// bonusMax : étoiles données ou retirées d'un coup, au plus.
const bonusMax = 20

// bonus : un parent donne (ou retire) des étoiles, avec un motif.
func (m *Module) bonus(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	e, ok := m.enfantCible(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Enfant introuvable.")
		return
	}
	n, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("etoiles")), 10, 64)
	if err != nil || n == 0 || n < -bonusMax || n > bonusMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("De −%d à +%d étoiles (pas 0).", bonusMax, bonusMax))
		return
	}
	motif := strings.TrimSpace(r.PostFormValue("motif"))
	if l := utf8.RuneCountInString(motif); l < 1 || l > 80 {
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez pourquoi (80 caractères au plus).")
		return
	}
	// Solde, double envoi et ajout dans une transaction : deux envois en même
	// temps ne donnent pas deux fois le bonus, et un retrait pendant une
	// demande de récompense ne fait pas passer le solde sous zéro.
	var deja int64
	pasAssez, dispo := false, int64(0)
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Double envoi : le même bonus à l'instant n'est pas répété. Cherché
		// avant le solde : le premier envoi a pu le vider.
		var err error
		deja, err = q.BonusIdentiqueRecent(ctx, donnees.BonusIdentiqueRecentParams{EnfantID: e.ID, Etoiles: n, Motif: motif, Le: time.Now().Unix() - 10})
		if err != nil || deja > 0 {
			return err
		}
		if n < 0 {
			sol, err := soldeAvec(ctx, q, e.ID)
			if err != nil {
				return err
			}
			if sol.Disponible+n < 0 {
				pasAssez, dispo = true, sol.Disponible
				return nil
			}
		}
		return q.AjouterBonus(ctx, donnees.AjouterBonusParams{FamilleID: c.Famille.ID, EnfantID: e.ID, Etoiles: n, Motif: motif,
			Par: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Le: time.Now().Unix()})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if pasAssez {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%s n'a que %d ⭐.", e.Nom, dispo))
		return
	}
	if deja == 0 {
		texte := fmt.Sprintf("+%d ⭐ pour %s : %s", n, e.Nom, motif)
		if n < 0 {
			texte = fmt.Sprintf("%d ⭐ pour %s : %s", n, e.Nom, motif)
		}
		m.a.PublierPour(c, mod, texte, append(m.a.Parents(ctx, c), e.ID))
	}
	m.a.Flash(w, "Étoiles enregistrées ⭐")
	m.a.Rediriger(w, r, fmt.Sprintf("/enfants/enfant/%d", e.ID))
}

// nomEnfant : le prénom pour les notifications (« l'enfant » si la lecture
// échoue : la notification reste lisible, l'erreur va au journal).
func (m *Module) nomEnfant(r *http.Request, c *appli.Contexte, id int64) string {
	e, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Journal.Error("enfants : lecture de l'enfant", "membre", id, "erreur", err)
		return "l'enfant"
	}
	return e.Nom
}

func (m *Module) recompense(r *http.Request, c *appli.Contexte) (donnees.Recompense, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Recompense{}, sql.ErrNoRows
	}
	return m.a.Q.RecompenseParID(r.Context(), donnees.RecompenseParIDParams{ID: id, FamilleID: c.Famille.ID})
}

// demander : l'enfant demande une récompense ; ses étoiles sont réservées
// jusqu'à la décision d'un parent.
func (m *Module) demander(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if c.EstParent() {
		m.a.Echec(w, r, http.StatusBadRequest, "C'est l'enfant qui demande sa récompense.")
		return
	}
	rec, err := m.recompense(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Récompense introuvable.")
		return
	}
	// Vérifié et enregistré dans une transaction : deux demandes en même
	// temps ne dépensent pas deux fois les mêmes étoiles.
	pasAssez, deja := false, false
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Déjà demandée et pas encore décidée (double envoi) : pas de seconde demande.
		if n, err := q.EchangeEnAttente(ctx, donnees.EchangeEnAttenteParams{RecompenseID: rec.ID, EnfantID: c.Membre.ID}); err != nil {
			return err
		} else if n > 0 {
			deja = true
			return nil
		}
		g, err := q.EtoilesGagnees(ctx, c.Membre.ID)
		if err != nil {
			return err
		}
		e, err := q.EtoilesEchangees(ctx, c.Membre.ID)
		if err != nil {
			return err
		}
		// Étoiles données ou retirées par un parent : comme le solde affiché.
		b, err := q.EtoilesBonus(ctx, c.Membre.ID)
		if err != nil {
			return err
		}
		if g+b-e.Depensees-e.Reservees < rec.Prix {
			pasAssez = true
			return nil
		}
		_, err = q.CreerEchange(ctx, donnees.CreerEchangeParams{RecompenseID: rec.ID, EnfantID: c.Membre.ID, Prix: rec.Prix, DemandeLe: time.Now().Unix()})
		return err
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if pasAssez {
		m.a.Echec(w, r, http.StatusBadRequest, "Pas encore assez d'étoiles ⭐")
		return
	}
	if deja {
		m.renvoyer(w, r, c, c.Membre.ID)
		return
	}
	m.a.PublierPour(c, mod, fmt.Sprintf("%s voudrait « %s » %s (%d ⭐)", c.Membre.Nom, rec.Titre, rec.Emoji, rec.Prix), m.a.Parents(r.Context(), c))
	appli.Notifier(w, "Demande envoyée aux parents 🎁", false)
	m.renvoyer(w, r, c, c.Membre.ID)
}

// deciderEchange : un parent confirme (les étoiles sont dépensées) ou refuse
// (elles sont rendues).
func (m *Module) deciderEchange(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := m.a.Q.EchangeParID(ctx, donnees.EchangeParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Demande introuvable.")
		return
	}
	etat := map[string]string{"confirmer": "confirme", "refuser": "refuse"}[r.PathValue("decision")]
	if etat == "" {
		m.a.Echec(w, r, http.StatusNotFound, "Décision inconnue.")
		return
	}
	n, err := m.a.Q.DeciderEchange(ctx, donnees.DeciderEchangeParams{
		Etat: etat, DecidePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, DecideLe: sql.NullInt64{Int64: time.Now().Unix(), Valid: true}, ID: e.ID, FamilleID: c.Famille.ID,
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n > 0 {
		enfant := m.nomEnfant(r, c, e.EnfantID)
		pour := append(m.a.Parents(ctx, c), e.EnfantID) // l'enfant et les parents
		if etat == "confirme" {
			m.a.PublierPour(c, mod, fmt.Sprintf("🎉 %s a gagné « %s » %s !", enfant, e.Titre, e.Emoji), pour)
		} else {
			m.a.PublierPour(c, mod, fmt.Sprintf("%s : « %s » sera pour une autre fois", enfant, e.Titre), pour)
		}
	}
	m.renvoyer(w, r, c, e.EnfantID)
}

// Formulaires (parents) : missions et récompenses.

type formMission struct {
	Nouvelle bool
	Mission  donnees.Mission
	Regle    repetition.Regle
	Enfants  []donnees.Membre
}

func (m *Module) enfants(r *http.Request, c *appli.Contexte) ([]donnees.Membre, error) {
	membres, err := m.a.Membres(r.Context(), c)
	var out []donnees.Membre
	for _, mb := range membres {
		if mb.Role == appli.RoleEnfant {
			out = append(out, mb)
		}
	}
	return out, err
}

func (m *Module) formMission(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formMission{Nouvelle: r.PathValue("id") == ""}
	var err error
	if f.Enfants, err = m.enfants(r, c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if len(f.Enfants) == 0 {
		m.a.Flash(w, "Ajoutez d'abord un enfant à la famille")
		http.Redirect(w, r, "/famille", http.StatusSeeOther)
		return
	}
	if f.Nouvelle {
		f.Mission = donnees.Mission{Etoiles: 1, Categorie: "menage"}
		f.Mission.EnfantID, _ = strconv.ParseInt(r.URL.Query().Get("enfant"), 10, 64)
		f.Regle = repetition.Regle{Type: repetition.Jour}
	} else {
		if f.Mission, err = m.mission(r, c); err != nil {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Mission introuvable", "Cette mission n'existe plus.")
			return
		}
		f.Regle = repetition.Lire(f.Mission.Repetition)
	}
	m.a.Afficher(w, r, c, "enfants/mission", map[bool]string{true: "Nouvelle mission", false: "Modifier la mission"}[f.Nouvelle], mod, f)
}

// Categories de missions.
var categoriesMission = map[string]string{"menage": "🧹", "devoirs": "📚", "routine": "🪥", "autre": "⭐"}

type saisieMission struct {
	enfant       int64
	enfants      []int64 // nouvelle mission : un ou plusieurs enfants
	titre, emoji string
	etoiles      int64
	categorie    string
	regle        repetition.Regle
	// sansVerification : « Pas besoin de vérifier » (1) : cochée par
	// l'enfant, la mission est validée tout de suite.
	sansVerification int64
}

func (m *Module) lireMission(r *http.Request, c *appli.Contexte) (saisieMission, string) {
	var s saisieMission
	if err := r.ParseForm(); err != nil {
		return s, "Formulaire invalide."
	}
	f := r.PostForm
	// Une nouvelle mission peut être donnée à plusieurs enfants (une
	// mission chacun) ; une mission existante reste à un seul enfant.
	if len(f["enfant"]) > 10 {
		return s, "Choisissez un enfant."
	}
	for _, v := range f["enfant"] {
		id, _ := strconv.ParseInt(v, 10, 64)
		if mb, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID}); err != nil || mb.Role != appli.RoleEnfant {
			return s, "Choisissez un enfant."
		}
		if !slices.Contains(s.enfants, id) {
			s.enfants = append(s.enfants, id)
		}
	}
	if len(s.enfants) == 0 {
		return s, "Choisissez un enfant."
	}
	s.enfant = s.enfants[0]
	s.titre = strings.TrimSpace(f.Get("titre"))
	if n := utf8.RuneCountInString(s.titre); n < 1 || n > 80 {
		return s, "Le titre doit faire entre 1 et 80 caractères."
	}
	s.etoiles, _ = strconv.ParseInt(f.Get("etoiles"), 10, 64)
	if s.etoiles < 1 || s.etoiles > 5 {
		return s, "De 1 à 5 étoiles."
	}
	s.categorie = f.Get("categorie")
	defaut, ok := categoriesMission[s.categorie]
	if !ok {
		return s, "Catégorie inconnue."
	}
	s.emoji = taches.DevinerEmoji(s.titre)
	if s.emoji == "✅" {
		s.emoji = defaut
	}
	if f.Get("sans_verification") == "1" {
		s.sansVerification = 1
	}
	var err error
	if s.regle, err = repetition.DepuisFormulaire(f); err != nil {
		return s, err.Error()
	}
	return s, ""
}

func (m *Module) creerMission(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	s, msg := m.lireMission(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var prevenir []int64 // les enfants qui ont vraiment reçu la mission
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		maintenant := time.Now().Unix()
		for _, enfant := range s.enfants {
			// Double envoi : la même mission, donnée à l'instant, n'est pas répétée.
			if deja, err := q.MissionIdentiqueRecente(ctx, donnees.MissionIdentiqueRecenteParams{FamilleID: c.Famille.ID, EnfantID: enfant, Titre: s.titre,
				Etoiles: s.etoiles, Categorie: s.categorie, Repetition: s.regle.String(), SansVerification: s.sansVerification,
				CreePar: appli.IDMembre(c), CreeLe: maintenant - 10}); err != nil {
				return err
			} else if deja > 0 {
				continue
			}
			if _, err := q.CreerMission(ctx, donnees.CreerMissionParams{
				FamilleID: c.Famille.ID, EnfantID: enfant, Titre: s.titre, Emoji: s.emoji, Etoiles: s.etoiles,
				Categorie: s.categorie, Repetition: s.regle.String(), SansVerification: s.sansVerification, CreePar: appli.IDMembre(c), CreeLe: maintenant,
			}); err != nil {
				return err
			}
			prevenir = append(prevenir, enfant)
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if len(prevenir) > 0 {
		m.a.PublierPour(c, mod, fmt.Sprintf("Nouvelle mission : « %s » %s (%d ⭐)", s.titre, s.emoji, s.etoiles), prevenir)
	}
	if len(s.enfants) > 1 {
		m.a.Flash(w, fmt.Sprintf("Mission ajoutée pour %d enfants ⭐", len(s.enfants)))
		m.a.Rediriger(w, r, "/enfants")
		return
	}
	m.a.Flash(w, "Mission ajoutée ⭐")
	m.a.Rediriger(w, r, fmt.Sprintf("/enfants/enfant/%d", s.enfant))
}

func (m *Module) modifierMission(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	s, msg := m.lireMission(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	var err2 error
	if s.enfant != mi.EnfantID {
		// Autre enfant : les étoiles déjà gagnées restent au premier. La
		// mission est archivée et recréée pour le nouvel enfant (les étoiles
		// sont comptées par mission ; la déplacer les déplacerait aussi).
		err2 = m.a.Transaction(ctx, func(q *donnees.Queries) error {
			if err := q.RetirerMission(ctx, donnees.RetirerMissionParams{ID: mi.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
			_, err := q.CreerMission(ctx, donnees.CreerMissionParams{
				FamilleID: c.Famille.ID, EnfantID: s.enfant, Titre: s.titre, Emoji: s.emoji, Etoiles: s.etoiles,
				Categorie: s.categorie, Repetition: s.regle.String(), SansVerification: s.sansVerification, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix(),
			})
			return err
		})
	} else {
		err2 = m.a.Transaction(ctx, func(q *donnees.Queries) error {
			if err := q.ModifierMission(ctx, donnees.ModifierMissionParams{
				EnfantID: s.enfant, Titre: s.titre, Emoji: s.emoji, Etoiles: s.etoiles, Categorie: s.categorie,
				Repetition: s.regle.String(), SansVerification: s.sansVerification, ID: mi.ID, FamilleID: c.Famille.ID,
			}); err != nil {
				return err
			}
			return changerPeriode(ctx, q, mi, s.regle, c.Maintenant())
		})
	}
	if err2 != nil {
		m.a.ErreurInterne(w, r, err2)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Mission enregistrée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/enfants/enfant/%d", s.enfant))
}

// changerPeriode : la répétition d'une mission change. Ce qui a déjà été fait
// (ou marqué « pas fait ») dans la période en cours de la nouvelle règle y
// compte : la mission ne rapporte pas ses étoiles deux fois.
func changerPeriode(ctx context.Context, q *donnees.Queries, mi donnees.Mission, regle repetition.Regle, maintenant time.Time) error {
	ancienne, _ := repetition.Lire(mi.Repetition).Occurrence(maintenant)
	nouvelle, _ := regle.Occurrence(maintenant)
	if ancienne == nouvelle {
		return nil
	}
	dedans := func(le int64) bool {
		jour := time.Unix(le, 0).In(maintenant.Location())
		// « Une seule fois » n'a pas de période : seul compte ce qui est fait
		// aujourd'hui (sinon une mission faite avant était archivée aussitôt).
		if !regle.Repete() {
			return repetition.CleJour(jour) == repetition.CleJour(maintenant)
		}
		cle, _ := regle.Occurrence(jour)
		return cle == nouvelle
	}
	// La dernière fois faite, même hier : « chaque jour » devenu « chaque mois ».
	if x, err := q.DerniereMissionFaite(ctx, mi.ID); err == nil {
		vers := x.Occurrence
		switch {
		// Cochée hier pour cette semaine, à valider ou validée aujourd'hui, et
		// devenue « une seule fois » : c'est cette fois-là.
		case dedans(x.CocheLe), !regle.Repete() && x.Occurrence == ancienne && (x.Etat == Attente || dedans(x.DecideLe.Int64)):
			vers = nouvelle
		// Restée « unique », elle ferait disparaître la mission si elle
		// redevenait « une seule fois ».
		case x.Occurrence == repetition.CleUnique:
			vers = repetition.CleJour(time.Unix(x.CocheLe, 0).In(maintenant.Location()))
		}
		if err := q.ChangerPeriodeFaite(ctx, donnees.ChangerPeriodeFaiteParams{Nouvelle: vers, MissionID: mi.ID, Ancienne: x.Occurrence}); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	id := sql.NullInt64{Int64: mi.ID, Valid: true}
	x, err := q.DernierePasFaite(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	vers := x.Occurrence
	if dedans(x.Le) {
		vers.String = nouvelle
	} else if vers.String == repetition.CleUnique { // pareil : le jour du retrait
		vers.String = repetition.CleJour(time.Unix(x.Le, 0).In(maintenant.Location()))
	}
	return q.ChangerPeriodePasFaite(ctx, donnees.ChangerPeriodePasFaiteParams{Nouvelle: vers, MissionID: id, Ancienne: x.Occurrence})
}

func (m *Module) supprimerMission(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	mi, err := m.mission(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Mission introuvable.")
		return
	}
	if err := m.a.Q.RetirerMission(r.Context(), donnees.RetirerMissionParams{ID: mi.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Mission supprimée (les étoiles gagnées sont gardées)")
	m.a.Rediriger(w, r, fmt.Sprintf("/enfants/enfant/%d", mi.EnfantID))
}

type formRecompense struct {
	Nouvelle   bool
	Recompense donnees.Recompense
	Emojis     []string
}

var emojisRecompense = []string{
	"🎁", "💶", "🍦", "🎮", "📺", "🎬", "🧸", "📚", "🎨", "⚽", "🛝", "🍕",
	"🌙", "🎢", "🏊", "🚲", "🍫", "🍰", "🎟️", "🏕️", "🎤", "🧩", "📱", "🛍️",
}

func (m *Module) formRecompense(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formRecompense{Nouvelle: r.PathValue("id") == "", Emojis: emojisRecompense}
	if f.Nouvelle {
		f.Recompense = donnees.Recompense{Emoji: "🎁", Prix: 10}
	} else {
		var err error
		if f.Recompense, err = m.recompense(r, c); err != nil {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Récompense introuvable", "Cette récompense n'existe plus.")
			return
		}
	}
	m.a.Afficher(w, r, c, "enfants/recompense", map[bool]string{true: "Nouvelle récompense", false: "Modifier la récompense"}[f.Nouvelle], mod, f)
}

func lireRecompense(r *http.Request) (titre, emoji string, prix int64, msg string) {
	titre = strings.TrimSpace(r.PostFormValue("titre"))
	if n := utf8.RuneCountInString(titre); n < 1 || n > 60 {
		return "", "", 0, "Le nom doit faire entre 1 et 60 caractères."
	}
	prix, err := strconv.ParseInt(r.PostFormValue("prix"), 10, 64)
	if err != nil || prix < 1 || prix > 9999 {
		return "", "", 0, "Prix : de 1 à 9999 étoiles."
	}
	emoji = appli.LireEmoji(r.PostFormValue("emoji"), "🎁") // grille ou « Autre »
	return titre, emoji, prix, ""
}

func (m *Module) creerRecompense(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	titre, emoji, prix, msg := lireRecompense(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	var deja int64
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		// Double envoi : la même récompense, ajoutée à l'instant, n'est pas répétée.
		maintenant := time.Now().Unix()
		if deja, err = q.RecompenseIdentiqueRecente(ctx, donnees.RecompenseIdentiqueRecenteParams{FamilleID: c.Famille.ID, Titre: titre, Emoji: emoji,
			Prix: prix, CreeLe: maintenant - 10}); err != nil || deja > 0 {
			return err
		}
		_, err = q.CreerRecompense(ctx, donnees.CreerRecompenseParams{FamilleID: c.Famille.ID, Titre: titre, Emoji: emoji, Prix: prix, CreeLe: maintenant})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if deja == 0 {
		m.a.Publier(c, mod, fmt.Sprintf("Nouvelle récompense : « %s » %s (%d ⭐)", titre, emoji, prix))
	}
	m.a.Flash(w, "Récompense ajoutée 🎁")
	m.a.Rediriger(w, r, "/enfants")
}

func (m *Module) modifierRecompense(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, err := m.recompense(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Récompense introuvable.")
		return
	}
	titre, emoji, prix, msg := lireRecompense(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierRecompense(r.Context(), donnees.ModifierRecompenseParams{Titre: titre, Emoji: emoji, Prix: prix, ID: rec.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Récompense enregistrée ✓")
	m.a.Rediriger(w, r, "/enfants")
}

func (m *Module) supprimerRecompense(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, err := m.recompense(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Récompense introuvable.")
		return
	}
	if err := m.a.Q.RetirerRecompense(r.Context(), donnees.RetirerRecompenseParams{ID: rec.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Récompense retirée")
	m.a.Rediriger(w, r, "/enfants")
}
