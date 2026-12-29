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
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Tour de rôle et « ⏭️ Passer au suivant ».
//
// L'occurrence n° n (Regle.Numero) revient au membre n° n modulo leur
// nombre. Passer son tour ajoute une ligne (table taches_tours_passes) au
// numéro de l'occurrence du jour : à partir de ce numéro, tout est décalé
// d'un cran. La tâche du jour revient donc au suivant, et la suite
// continue à partir de lui. Les jours d'avant gardent leur membre (agenda).
//
// Absences (agenda) : le jour où celui dont c'est le tour est absent, la
// tâche revient au premier membre présent après lui. Le tour lui-même ne
// bouge pas : à son retour, chacun retrouve ses jours. Tout le monde est
// absent : personne n'est remplacé.

// decalages : par tâche, les numéros d'occurrence où le tour a été passé
// (dans l'ordre croissant).
type decalages map[int64][]int64

// avant : le décalage de l'occurrence numero (passes de numéro <= au sien).
func (d decalages) avant(tache, numero int64) int64 {
	var n int64
	for _, x := range d[tache] {
		if x <= numero {
			n++
		}
	}
	return n
}

// passer : un tour passé, d'un cran ou plus (des membres absents sautés).
func (d decalages) passer(tache, numero, crans int64) {
	for range crans {
		d[tache] = append(d[tache], numero)
	}
}

// tours : ce qui décide à qui revient une tâche à tour de rôle.
type tours struct {
	dec decalages
	abs appli.Absences
}

// saut : combien de membres absents sauter, à partir du décalage dec.
func (s tours) saut(tour []*donnees.Membre, numero, dec int64, jour string) int64 {
	for k := range int64(len(tour)) {
		if !s.abs.Absent(tour[rang(numero, dec+k, len(tour))].ID, jour) {
			return k
		}
	}
	return 0
}

// place : à qui revient l'occurrence numero le jour jour, à qui elle
// reviendrait sans absence, et le décalage du premier.
func (s tours) place(tache int64, tour []*donnees.Membre, numero int64, jour string) (qui, prevu *donnees.Membre, dec int64) {
	d := s.dec.avant(tache, numero)
	dec = d + s.saut(tour, numero, d, jour)
	return tour[rang(numero, dec, len(tour))], tour[rang(numero, d, len(tour))], dec
}

// suivant : à qui passer le tour (nil : personne d'autre n'est là), et de
// combien de crans décaler la suite.
func (s tours) suivant(tache int64, tour []*donnees.Membre, numero int64, jour string) (*donnees.Membre, int64) {
	actuel, _, dec := s.place(tache, tour, numero, jour)
	dec++
	dec += s.saut(tour, numero, dec, jour)
	qui := tour[rang(numero, dec, len(tour))]
	if qui.ID == actuel.ID || s.abs.Absent(qui.ID, jour) {
		return nil, 0
	}
	return qui, dec - s.dec.avant(tache, numero)
}

// jourFait : le jour où la fois p sera faite (pour les absences) : son jour
// prévu, ou aujourd'hui si elle est en retard ou sans jour précis.
func jourFait(p passage, aujourdhui string) string { return max(p.Jour, aujourdhui) }

// toursFamille : les tours passés des tâches en cours de la famille, et les
// absences à partir du jour depuis.
func (m *Module) toursFamille(ctx context.Context, famille int64, depuis string) (tours, error) {
	l, err := m.a.Q.ToursPassesFamille(ctx, famille)
	if err != nil {
		return tours{}, err
	}
	s := tours{dec: decalages{}}
	for _, x := range l {
		s.dec.passer(x.TacheID, x.Numero, x.Crans)
	}
	s.abs, err = m.a.AbsencesDepuis(ctx, famille, depuis)
	return s, err
}

// toursTache : la même chose pour une seule tâche ; nb : le nombre de tours
// passés (voir PasserTour).
func (m *Module) toursTache(ctx context.Context, t donnees.Tache, depuis string) (s tours, nb int, err error) {
	l, err := m.a.Q.ToursPassesTache(ctx, t.ID)
	if err != nil {
		return s, 0, err
	}
	s.dec = decalages{}
	for _, x := range l {
		s.dec.passer(t.ID, x.Numero, x.Crans)
	}
	s.abs, err = m.a.AbsencesDepuis(ctx, t.FamilleID, depuis)
	return s, len(l), err
}

// rang : la place dans le tour (0 à n-1) de l'occurrence numero.
func rang(numero, decalage int64, n int) int {
	k := (numero + decalage) % int64(n)
	if k < 0 {
		k += int64(n)
	}
	return int(k)
}

// garderTour : les membres du tour changent (l'un quitte la famille, ou le
// formulaire en ajoute ou en retire). Sans rien faire, « n° n modulo leur
// nombre » redonnerait toutes les fois à d'autres. Celui dont c'est le tour le
// garde (parti : le suivant), et la suite continue à partir de lui.
// avant, apres : les membres du tour, dans l'ordre. Tout passe par q (une
// seule connexion à la base : le reste attendrait la fin de la transaction).
func garderTour(ctx context.Context, q *donnees.Queries, t donnees.Tache, avant, apres []int64, maintenant time.Time) error {
	if len(avant) == 0 || len(apres) < 2 || slices.Equal(avant, apres) {
		return nil
	}
	regle := repetition.Lire(t.Repetition)
	var d derniere
	if regle.Type == repetition.Apres {
		l, err := q.DernieresFaites(ctx, donnees.DernieresFaitesParams{FamilleID: t.FamilleID, TacheID: t.ID})
		if err != nil {
			return err
		}
		d = lireDernieres(l, maintenant.Location())[t.ID]
	}
	p := passageDuJour(t, regle, maintenant, d)
	numero := p.Numero
	if _, err := q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
		numero++ // déjà faite : c'est la prochaine qu'il faut garder
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	passes, err := q.ToursPassesTache(ctx, t.ID)
	if err != nil {
		return err
	}
	dec := decalages{}
	for _, x := range passes {
		dec.passer(t.ID, x.Numero, x.Crans)
	}
	deja := dec.avant(t.ID, numero)
	place := -1
	for i := range avant {
		if place = slices.Index(apres, avant[rang(numero, deja+int64(i), len(avant))]); place >= 0 {
			break
		}
	}
	if place < 0 {
		return nil // plus personne de l'ancien tour
	}
	crans := rang(int64(place), -int64(rang(numero, deja, len(apres))), len(apres))
	if crans == 0 {
		return nil
	}
	return q.DecalerTour(ctx, donnees.DecalerTourParams{TacheID: t.ID, Numero: numero, Crans: int64(crans)})
}

// departTour : un membre quitte la famille. Les tours où il était continuent
// sans lui, sans changer de main.
func departTour(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
	l, err := q.TachesDuTour(ctx, donnees.TachesDuTourParams{FamilleID: famille, MembreID: membre})
	if err != nil || len(l) == 0 {
		return err
	}
	f, err := q.FamilleParID(ctx, famille)
	if err != nil {
		return err
	}
	lieu, err := time.LoadLocation(f.Fuseau)
	if err != nil {
		lieu = time.UTC
	}
	membres, err := q.MembresDeFamille(ctx, famille)
	if err != nil {
		return err
	}
	parID := appli.MembresParID(membres)
	delete(parID, membre)
	for _, t := range l {
		apres := idsTour(t.Tour, parID)
		parID[membre] = &donnees.Membre{ID: membre}
		avant := idsTour(t.Tour, parID)
		delete(parID, membre)
		if err := garderTour(ctx, q, t, avant, apres, time.Now().In(lieu)); err != nil {
			return err
		}
	}
	return nil
}

// idsTour : les membres du tour encore dans la famille.
func idsTour(tour string, parID map[int64]*donnees.Membre) []int64 {
	var out []int64
	for _, m := range membresTour(donnees.Tache{Tour: tour}, parID) {
		out = append(out, m.ID)
	}
	return out
}

// passer : « ⏭️ Passer au suivant » : celui dont c'est le tour (ou un
// parent) donne la tâche du jour au membre suivant du tour.
func (m *Module) passer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	tour := membresTour(t, appli.MembresParID(membres))
	if len(tour) < 2 {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche n'est pas à tour de rôle.")
		return
	}
	p, err := m.passageDe(ctx, c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if !p.AFaire || p.AVenir {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche n'est pas prévue aujourd'hui.")
		return
	}
	if _, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche est déjà faite.")
		return
	}
	auj := repetition.CleJour(c.Maintenant())
	s, nb, err := m.toursTache(ctx, t, auj)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	numero := p.Numero
	actuel, _, _ := s.place(t.ID, tour, numero, jourFait(p, auj))
	suivant, crans := s.suivant(t.ID, tour, numero, jourFait(p, auj))
	// La page montrait un autre membre : le tour vient d'être passé (double
	// envoi, ou un autre l'a passé entre-temps).
	if de, err := strconv.ParseInt(r.PostFormValue("de"), 10, 64); err == nil && de != actuel.ID {
		m.a.Echec(w, r, http.StatusConflict, "Le tour vient déjà d'être passé à "+actuel.Nom+".")
		return
	}
	if !c.EstParent() && actuel.ID != c.Membre.ID {
		m.a.Echec(w, r, http.StatusForbidden, "Seul celui dont c'est le tour (ou un parent) peut le passer.")
		return
	}
	if suivant == nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Tous les autres sont absents ce jour-là.")
		return
	}
	n, err := m.a.Q.PasserTour(ctx, donnees.PasserTourParams{
		Numero: numero, Crans: crans, DeMembre: sql.NullInt64{Int64: actuel.ID, Valid: true}, AMembre: sql.NullInt64{Int64: suivant.ID, Valid: true},
		PassePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, PasseLe: time.Now().Unix(),
		TacheID: t.ID, FamilleID: c.Famille.ID, Deja: int64(nb),
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n == 0 {
		// Passé par un autre au même moment : rien n'est fait deux fois.
		m.a.Echec(w, r, http.StatusConflict, "Le tour vient déjà d'être passé.")
		return
	}
	// Annonce : à celui qui la reçoit (et à celui dont c'était le tour, si
	// c'est un parent qui l'a passé).
	texte := fmt.Sprintf("%s passe son tour : « %s » %s, c'est pour %s", actuel.Nom, t.Titre, t.Emoji, suivant.Nom)
	if actuel.ID != c.Membre.ID {
		texte = fmt.Sprintf("%s a passé le tour de %s : « %s » %s, c'est pour %s", c.Membre.Nom, actuel.Nom, t.Titre, t.Emoji, suivant.Nom)
	}
	m.annoncer(ctx, c, t, texte, []int64{suivant.ID, actuel.ID})
	appli.Notifier(w, "C'est au tour de "+suivant.Nom+" ⏭️", false)
	m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
}

// histoPasses : les tours passés récents, en lignes d'historique.
func (m *Module) histoPasses(ctx context.Context, c *appli.Contexte, depuis int64, parID map[int64]*donnees.Membre) ([]ligneHisto, []int64, error) {
	l, err := m.a.Q.HistoriqueToursPasses(ctx, donnees.HistoriqueToursPassesParams{FamilleID: c.Famille.ID, Depuis: depuis, MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		return nil, nil, err
	}
	var lignes []ligneHisto
	var quand []int64
	for _, p := range l {
		lh := ligneHisto{Titre: p.Titre, Emoji: p.Emoji, Heure: c.Heure(p.PasseLe).Format("15:04"), Passe: true}
		if p.PassePar.Valid {
			lh.ParQui = parID[p.PassePar.Int64]
		}
		if p.DeMembre.Valid {
			lh.De = parID[p.DeMembre.Int64]
		}
		if p.AMembre.Valid {
			lh.A = parID[p.AMembre.Int64]
		}
		lignes = append(lignes, lh)
		quand = append(quand, p.PasseLe)
	}
	return lignes, quand, nil
}
