// SPDX-License-Identifier: GPL-3.0-or-later

// Package tududi : reprise d'une sauvegarde de Tududi (gestionnaire de
// tâches), pour s'en passer ensuite. Tout arrive en privé : seul celui qui
// envoie le fichier le voit.
//
//   - Droits : les parents, chacun pour lui.
//   - Le fichier est écrit sur le disque le temps de la lecture (jamais en
//     entier en mémoire), puis effacé.
//   - Tout ou rien : une transaction ; les pièces jointes viennent après.
//   - Ce qui a déjà été repris (table reprises) ne revient pas, même modifié
//     ou supprimé ici depuis.
//   - Un bilan reste dans une note privée : repris, à vérifier, pas repris.
package tududi

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/habitudes"
	"familycocon/internal/notes"
	"familycocon/internal/projets"
	"familycocon/internal/taches"
)

const (
	source = "tududi"
	// archiveMax : notes « tâches finies », au plus, par reprise.
	archiveMax = 50
)

// Module : la reprise.
type Module struct {
	a  *appli.App
	un sync.Mutex // une reprise à la fois (mémoire)
}

// Brancher ajoute la page.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /moi/tududi", "", appli.Parent, m.page)
	a.Route("POST /moi/tududi", "", appli.Parent, m.envoyer)
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, _, membre int64) error {
		return q.OublierReprises(ctx, membre)
	})
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.a.Afficher(w, r, c, "moi/tududi", "Reprendre Tududi", "", struct{ Mo int }{appli.TailleMaxTududi >> 20})
}

// refus : la reprise est impossible, rien n'est écrit ; le texte est montré.
type refus string

func (e refus) Error() string { return string(e) }

func (m *Module) envoyer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !m.un.TryLock() {
		m.a.Echec(w, r, http.StatusServiceUnavailable, "Une reprise est déjà en cours : réessayez dans un instant.")
		return
	}
	defer m.un.Unlock()
	defer debug.FreeOSMemory()
	dossier, err := os.MkdirTemp(m.a.Config.Donnees, "tududi-*.tmp")
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	defer func() {
		if err := os.RemoveAll(dossier); err != nil {
			m.a.Journal.Warn("dossier provisoire non effacé", "dossier", dossier, "erreur", err)
		}
	}()
	chemin := filepath.Join(dossier, "sauvegarde")
	if statut, msg := recevoir(chemin, r.Body); msg != "" {
		m.a.Echec(w, r, statut, msg)
		return
	}
	s, err := lire(chemin, dossier)
	switch {
	case errors.Is(err, errTropGros):
		m.a.Echec(w, r, http.StatusBadRequest, "Sauvegarde trop grosse pour être reprise d'un coup.")
		return
	case errors.Is(err, errFormat):
		m.a.Echec(w, r, http.StatusBadRequest, "Ce fichier n'est pas une sauvegarde de Tududi (ou il est abîmé).")
		return
	case err != nil:
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Un téléphone qui se met en veille ne coupe pas la reprise en route.
	note, msg, err := m.ecrire(context.WithoutCancel(r.Context()), c, preparer(s, c.Maintenant()))
	var non refus
	if errors.As(err, &non) {
		m.a.Echec(w, r, http.StatusBadRequest, string(non))
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, mod := range []string{"taches", "projets", "notes", "habitudes"} {
		m.a.Publier(c, mod, "") // tout est privé : rien n'est annoncé
	}
	m.a.Flash(w, msg)
	m.a.Rediriger(w, r, fmt.Sprintf("/notes/%d", note))
}

// recevoir écrit le fichier envoyé (corps brut, voir app.js) sur le disque.
func recevoir(chemin string, corps io.Reader) (statut int, msg string) {
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return http.StatusInternalServerError, "Pas de place sur le serveur."
	}
	_, err = io.Copy(f, corps) // borné par le serveur (appli.TailleMaxTududi)
	if e := f.Close(); err == nil {
		err = e
	}
	var trop *http.MaxBytesError
	switch {
	case errors.As(err, &trop):
		return http.StatusRequestEntityTooLarge, fmt.Sprintf("Fichier trop gros (%d Mo au plus).", appli.TailleMaxTududi>>20)
	case err != nil:
		return http.StatusBadRequest, "Envoi interrompu : réessayez."
	}
	return 0, ""
}

// aJoindre : un fichier, une fois son objet créé.
type aJoindre struct {
	piece
	module string
	objet  int64
}

// ecriture : une reprise en cours d'écriture.
type ecriture struct {
	q          *donnees.Queries
	c          *appli.Contexte
	maintenant int64
	joindre    []aJoindre
	deja       int
	nb         struct{ projets, taches, notes, habitudes, finis int }
	categories map[string]int64
	projetDe   map[string]int64 // « projet:… » → projet créé ici
	verifier   []string
	perdus     []string
}

// nouveau : vrai si cet élément n'a jamais été repris (et le note).
func (e *ecriture) nouveau(ctx context.Context, cle string) (bool, error) {
	n, err := e.q.NoterReprise(ctx, donnees.NoterRepriseParams{MembreID: e.c.Membre.ID, Source: source, Cle: cle})
	if err == nil && n == 0 {
		e.deja++
	}
	return n > 0, err
}

// garder : les éléments jamais repris.
func garder[T any](ctx context.Context, e *ecriture, l []T, cle func(T) string) ([]T, error) {
	var out []T
	for _, x := range l {
		ok, err := e.nouveau(ctx, cle(x))
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, x)
		}
	}
	return out, nil
}

// ecrire enregistre le plan. note : la note du bilan ; msg : le résumé.
func (m *Module) ecrire(ctx context.Context, c *appli.Contexte, p *plan) (note int64, msg string, err error) {
	// Un module fermé cacherait ce qui vient d'être repris.
	var fermes []string
	for _, x := range []struct {
		cle, nom string
		requis   bool
	}{{"taches", "Tâches", true}, {"notes", "Notes", true}, {"projets", "Projets", len(p.projets) > 0}, {"habitudes", "Habitudes", len(p.habitudes) > 0}} {
		if x.requis && !c.Voit(x.cle) {
			fermes = append(fermes, x.nom)
		}
	}
	if len(fermes) > 0 {
		return 0, "", refus("Activez d'abord : " + strings.Join(fermes, ", ") + " (Réglages de la famille), puis recommencez.")
	}
	e := &ecriture{c: c, maintenant: time.Now().Unix(), categories: map[string]int64{}, projetDe: map[string]int64{}, verifier: p.verifier, perdus: p.perdus}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		e.q = q
		var err error
		if p.projets, err = garder(ctx, e, p.projets, func(x planProjet) string { return x.cle }); err != nil {
			return err
		}
		if p.taches, err = garder(ctx, e, p.taches, func(x planTache) string { return x.cle }); err != nil {
			return err
		}
		if p.notes, err = garder(ctx, e, p.notes, func(x planNote) string { return x.cle }); err != nil {
			return err
		}
		if p.habitudes, err = garder(ctx, e, p.habitudes, func(x planHabitude) string { return x.cle }); err != nil {
			return err
		}
		if p.finis, err = garder(ctx, e, p.finis, func(x planFini) string { return x.cle }); err != nil {
			return err
		}
		if err := e.places(ctx, p); err != nil {
			return err
		}
		for i, x := range p.projets {
			if err := e.projet(ctx, x, i); err != nil {
				return err
			}
		}
		for _, x := range p.taches {
			if err := e.tache(ctx, x); err != nil {
				return err
			}
		}
		for _, x := range p.notes {
			if _, err := e.note(ctx, x); err != nil {
				return err
			}
			e.nb.notes++
		}
		for _, x := range p.habitudes {
			if err := e.habitude(ctx, x); err != nil {
				return err
			}
		}
		if err := e.archive(ctx, p.finis); err != nil {
			return err
		}
		// Le bilan, sans les fichiers : ils sont joints après.
		note, err = e.note(ctx, planNote{titre: titreBilan(c), texte: e.bilan(nil, 0), cree: e.maintenant, change: e.maintenant})
		return err
	})
	if err != nil {
		return 0, "", err
	}
	joints, rates := m.joindre(ctx, c, e.joindre)
	if joints > 0 || len(rates) > 0 {
		n, err := m.a.Q.NoteParID(ctx, donnees.NoteParIDParams{ID: note, FamilleID: c.Famille.ID})
		if err == nil {
			_, err = m.a.Q.ModifierNote(ctx, donnees.ModifierNoteParams{Titre: n.Titre, Texte: e.bilan(rates, joints), Couleur: n.Couleur,
				Privee: 1, Avant: 0, ID: note, FamilleID: c.Famille.ID, ModifieLe: time.Now().Unix()})
		}
		if err != nil {
			return 0, "", err
		}
	}
	return note, e.message(joints, len(rates)), nil
}

// places : les plafonds de l'appli, vérifiés avant d'écrire.
func (e *ecriture) places(ctx context.Context, p *plan) error {
	famille := e.c.Famille.ID
	maintenant := e.c.Maintenant()
	minuit := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, e.c.Lieu).Unix()
	trop := func(quoi string, deja int64, n, max int) error {
		if n > 0 && deja+int64(n) > int64(max) {
			return refus(fmt.Sprintf("Trop de %s : %d à reprendre, %d déjà ici, %d au plus. Rangez d'abord dans Tududi, puis recommencez. Rien n'a été repris.", quoi, n, deja, max))
		}
		return nil
	}
	n, err := e.q.CompterTachesActives(ctx, donnees.CompterTachesActivesParams{FamilleID: famille, Depuis: minuit})
	if err != nil {
		return err
	}
	if err := trop("tâches ouvertes", n, len(p.taches), taches.TachesMax); err != nil {
		return err
	}
	if n, err = e.q.CompterProjets(ctx, famille); err != nil {
		return err
	}
	if err := trop("projets", n, len(p.projets), projets.ProjetsMax); err != nil {
		return err
	}
	if n, err = e.q.CompterNotesFamille(ctx, famille); err != nil {
		return err
	}
	// Les textes longs prennent plusieurs notes ; et l'archive, le bilan.
	nb := archiveMax + 1
	for _, x := range p.notes {
		nb += len(decouper(x.texte, notes.TexteMax))
	}
	for _, x := range p.taches {
		if x.entier != "" {
			nb += len(decouper(x.entier, notes.TexteMax))
		}
	}
	for _, x := range p.projets {
		if x.entier != "" {
			nb += len(decouper(x.entier, notes.TexteMax))
		}
	}
	return trop("notes", n, nb, notes.NotesMax)
}

func (e *ecriture) moi() sql.NullInt64 { return sql.NullInt64{Int64: e.c.Membre.ID, Valid: true} }

func (e *ecriture) fichiers(l []piece, module string, objet int64) {
	for _, x := range l {
		e.joindre = append(e.joindre, aJoindre{x, module, objet})
	}
}

func (e *ecriture) projet(ctx context.Context, x planProjet, rang int) error {
	p, err := e.q.CreerProjet(ctx, donnees.CreerProjetParams{FamilleID: e.c.Famille.ID, PersoDe: e.c.Membre.ID, Nom: x.nom, Emoji: "🎯",
		Couleur: int64(rang%8 + 1), Description: x.description, Objectif: x.objectif, CreeLe: x.cree})
	if err != nil {
		return err
	}
	if x.fini > 0 {
		if err := e.q.TerminerProjet(ctx, donnees.TerminerProjetParams{TermineLe: x.fini, ID: p.ID, FamilleID: e.c.Famille.ID}); err != nil {
			return err
		}
	}
	e.projetDe[x.cle] = p.ID
	e.nb.projets++
	e.fichiers(x.pieces, "projets", p.ID)
	return e.entier(ctx, "Projet : "+x.nom, x.entier, x.cree)
}

// entier : un texte trop long pour sa place, gardé dans une note.
func (e *ecriture) entier(ctx context.Context, titre, texte string, cree int64) error {
	if texte == "" {
		return nil
	}
	_, err := e.note(ctx, planNote{titre: titre, texte: texte, cree: cree, change: cree})
	return err
}

// note crée la note privée ; un long texte en prend plusieurs. Renvoie la
// première.
func (e *ecriture) note(ctx context.Context, x planNote) (int64, error) {
	l := decouper(strings.TrimSpace(x.texte), notes.TexteMax)
	var premiere int64
	for i, texte := range l {
		titre := couper(x.titre, notes.TitreMax)
		if len(l) > 1 {
			suite := fmt.Sprintf(" (%d/%d)", i+1, len(l))
			if x.titre == "" {
				titre = "Note"
			}
			titre = couper(titre, notes.TitreMax-longueur(suite)) + suite
		}
		var epinglee int64
		if x.epinglee && i == 0 {
			epinglee = 1
		}
		// Les suites un peu plus vieilles : elles restent rangées dans l'ordre.
		n, err := e.q.CreerNote(ctx, donnees.CreerNoteParams{FamilleID: e.c.Famille.ID, AuteurID: e.moi(), Titre: titre, Texte: texte,
			Couleur: 1, Epinglee: epinglee, Privee: 1, CreeLe: x.cree, ModifieLe: x.change - int64(i)})
		if err != nil {
			return 0, err
		}
		if i == 0 {
			premiere = n.ID
			e.fichiers(x.pieces, "notes", n.ID)
		}
	}
	return premiere, nil
}

// categorie personnelle de ce nom, créée au besoin ; 0 : plus de place.
func (e *ecriture) categorie(ctx context.Context, nom string) (sql.NullInt64, error) {
	rien := sql.NullInt64{}
	if nom == "" {
		return rien, nil
	}
	if len(e.categories) == 0 {
		l, err := e.q.CategoriesTaches(ctx, donnees.CategoriesTachesParams{MembreID: e.moi(), Parent: 1, FamilleID: e.c.Famille.ID, Moi: e.c.Membre.ID})
		if err != nil {
			return rien, err
		}
		for _, x := range l {
			if x.PersoDe == e.c.Membre.ID {
				e.categories[x.Nom] = x.ID
			}
		}
	}
	if id := e.categories[nom]; id > 0 {
		return sql.NullInt64{Int64: id, Valid: true}, nil
	}
	if len(e.categories) >= taches.CategoriesMax {
		return rien, nil
	}
	emoji := "📁"
	if nom == catATrier {
		emoji = "📥"
	}
	x, err := e.q.CreerCategorieTache(ctx, donnees.CreerCategorieTacheParams{FamilleID: e.c.Famille.ID, Nom: nom, Emoji: emoji,
		PersoDe: e.c.Membre.ID, CreeLe: e.maintenant})
	if err != nil {
		return rien, err
	}
	e.categories[nom] = x.ID
	return sql.NullInt64{Int64: x.ID, Valid: true}, nil
}

// duProjet : le projet de la tâche. Déjà repris une autre fois, il est
// retrouvé par son nom parmi les projets privés de ce membre.
func (e *ecriture) duProjet(ctx context.Context, x planTache) (sql.NullInt64, error) {
	if x.projetCle == "" {
		return sql.NullInt64{}, nil
	}
	if _, vu := e.projetDe[x.projetCle]; !vu {
		l, err := e.q.ProjetsFamille(ctx, donnees.ProjetsFamilleParams{FamilleID: e.c.Famille.ID, Membre: e.c.Membre.ID})
		if err != nil {
			return sql.NullInt64{}, err
		}
		e.projetDe[x.projetCle] = 0
		for _, p := range l {
			if p.PersoDe == e.c.Membre.ID && p.Nom == x.projetNom {
				e.projetDe[x.projetCle] = p.ID
				break
			}
		}
	}
	id := e.projetDe[x.projetCle]
	return sql.NullInt64{Int64: id, Valid: id > 0}, nil
}

func (e *ecriture) tache(ctx context.Context, x planTache) error {
	projet, err := e.duProjet(ctx, x)
	if err != nil {
		return err
	}
	categorie, err := e.categorie(ctx, x.categorie)
	if err != nil {
		return err
	}
	if !categorie.Valid && x.categorie != "" {
		e.verifier = append(e.verifier, "« "+uneLigne(x.titre)+" » : trop de catégories, rangée sans ("+uneLigne(x.categorie)+")")
	}
	var important int64
	if x.important {
		important = 1
	}
	t, err := e.q.CreerTache(ctx, donnees.CreerTacheParams{FamilleID: e.c.Famille.ID, Titre: x.titre, Emoji: taches.DevinerEmoji(x.titre),
		AssigneA: e.moi(), Repetition: x.repetition, CategorieID: categorie, Rappel: x.heure, DateRappel: x.date, Privee: 1,
		Description: x.description, Important: important, ProjetID: projet, CreePar: e.moi(), CreeLe: x.cree})
	if err != nil {
		return err
	}
	for i, y := range x.etapes {
		cochee := ""
		if y.faite && x.repetition == "" {
			cochee = "unique" // la clé d'une tâche « une fois »
		}
		if err := e.q.AjouterEtapeTache(ctx, donnees.AjouterEtapeTacheParams{TacheID: t.ID, Rang: int64(i), Texte: y.texte, Cochee: cochee}); err != nil {
			return err
		}
	}
	for _, y := range x.commentaires {
		if err := e.q.AjouterCommentaireTache(ctx, donnees.AjouterCommentaireTacheParams{TacheID: t.ID, MembreID: e.moi(), Texte: y.texte, CreeLe: y.le}); err != nil {
			return err
		}
	}
	if x.etat != "" {
		if err := e.q.ChangerEtatTache(ctx, donnees.ChangerEtatTacheParams{Etat: x.etat, EtatCle: "unique", ID: t.ID, FamilleID: e.c.Famille.ID}); err != nil {
			return err
		}
	}
	e.nb.taches++
	e.fichiers(x.pieces, "taches", t.ID)
	return e.entier(ctx, "Tâche : "+x.titre, x.entier, x.cree)
}

func (e *ecriture) habitude(ctx context.Context, x planHabitude) error {
	n, err := e.q.CompterHabitudes(ctx, donnees.CompterHabitudesParams{FamilleID: e.c.Famille.ID, MembreID: e.c.Membre.ID})
	if err != nil {
		return err
	}
	if n >= habitudes.HabitudesMax {
		e.perdus = append(e.perdus, fmt.Sprintf("Habitude « %s » (%d au plus par personne)", uneLigne(x.nom), habitudes.HabitudesMax))
		return nil
	}
	h, err := e.q.CreerHabitude(ctx, donnees.CreerHabitudeParams{FamilleID: e.c.Famille.ID, MembreID: e.c.Membre.ID, Nom: x.nom, Emoji: "🌱",
		Repetition: x.repetition, Cible: x.cible, Rappel: x.rappel, CreeLe: x.cree})
	if err != nil {
		return err
	}
	for jour, nombre := range x.jours {
		if err := e.q.NoterJourHabitude(ctx, donnees.NoterJourHabitudeParams{HabitudeID: h.ID, Jour: jour, Nombre: nombre}); err != nil {
			return err
		}
	}
	e.nb.habitudes++
	return nil
}

// archive : les tâches finies, les plus récentes d'abord.
func (e *ecriture) archive(ctx context.Context, l []planFini) error {
	if len(l) == 0 {
		return nil
	}
	slices.SortStableFunc(l, func(a, b planFini) int { return int(b.le - a.le) })
	// Des notes bien remplies, 50 au plus.
	var b strings.Builder
	place := notes.TexteMax * archiveMax * 9 / 10
	for _, x := range l {
		if k := longueur(x.texte) + 1; k <= place {
			place -= k
			b.WriteString(x.texte + "\n")
			e.nb.finis++
		}
	}
	if n := len(l) - e.nb.finis; n > 0 {
		e.perdus = append(e.perdus, appli.Pluriel(n, "tâche finie", "tâches finies")+", les plus anciennes ou les plus longues (archive pleine)")
	}
	_, err := e.note(ctx, planNote{titre: "Tududi : tâches finies", texte: b.String(), cree: e.maintenant, change: e.maintenant})
	return err
}

// joindre les fichiers, une fois tout enregistré. rates : ceux qui n'ont pas
// pu l'être.
func (m *Module) joindre(ctx context.Context, c *appli.Contexte, l []aJoindre) (n int, rates []string) {
	for _, x := range l {
		err := errors.New("absent de la sauvegarde")
		if x.chemin != "" {
			err = m.joindreUn(ctx, c, x)
		}
		if err != nil {
			rates = append(rates, x.nom)
			continue
		}
		n++
	}
	return n, rates
}

func (m *Module) joindreUn(ctx context.Context, c *appli.Contexte, x aJoindre) error {
	f, err := os.Open(x.chemin)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // lecture seule
	return m.a.GarderPiece(ctx, c, x.module, x.objet, x.nom, base64.NewDecoder(base64.StdEncoding, f))
}

// --- Bilan ---

func titreBilan(c *appli.Contexte) string {
	return "Reprise de Tududi du " + c.Maintenant().Format(formatJour)
}

// repris : « 12 tâches », « 3 projets »…
func (e *ecriture) repris() []string {
	var l []string
	for _, x := range []struct {
		n             int
		un, plusieurs string
	}{{e.nb.taches, "tâche", "tâches"}, {e.nb.projets, "projet", "projets"}, {e.nb.notes, "note", "notes"},
		{e.nb.habitudes, "habitude", "habitudes"}, {e.nb.finis, "tâche finie (archive)", "tâches finies (archive)"}} {
		if x.n > 0 {
			l = append(l, appli.Pluriel(x.n, x.un, x.plusieurs))
		}
	}
	return l
}

func (e *ecriture) message(joints, rates int) string {
	l := e.repris()
	if joints > 0 {
		l = append(l, appli.Pluriel(joints, "fichier", "fichiers"))
	}
	t := "Tududi : rien de nouveau"
	if len(l) > 0 {
		t = "Tududi repris ✓ " + strings.Join(l, ", ")
	}
	if e.deja > 0 {
		t += fmt.Sprintf(" · %d déjà là", e.deja)
	}
	if rates > 0 {
		t += " · " + appli.Pluriel(rates, "fichier refusé", "fichiers refusés")
	}
	return t
}

// bilan : le texte de la note, qui tient dans une seule note.
func (e *ecriture) bilan(rates []string, joints int) string {
	var b strings.Builder
	place := notes.TexteMax - 300
	liste := func(titre string, l []string) {
		if len(l) == 0 {
			return
		}
		b.WriteString("## " + titre + "\n")
		for i, x := range l {
			x = "- " + couper(x, 300) + "\n"
			if longueur(b.String())+longueur(x) > place {
				fmt.Fprintf(&b, "- … et %d autres\n", len(l)-i)
				break
			}
			b.WriteString(x)
		}
		b.WriteString("\n")
	}
	repris := e.repris()
	if joints > 0 {
		repris = append(repris, appli.Pluriel(joints, "fichier joint", "fichiers joints"))
	}
	if e.deja > 0 {
		repris = append(repris, appli.Pluriel(e.deja, "élément déjà là", "éléments déjà là")+" (pas ajouté deux fois)")
	}
	if len(repris) == 0 {
		repris = []string{"Rien : la sauvegarde est vide"}
	}
	b.WriteString("Tout est privé : vous seul le voyez.\n\n")
	liste("Repris", repris)
	var refuses []string
	for _, x := range rates {
		refuses = append(refuses, uneLigne(x))
	}
	liste("Fichiers pas repris (type refusé, plus de 10 Mo, ou absents)", refuses)
	liste("Pas repris", e.perdus)
	liste("À vérifier", e.verifier)
	return strings.TrimSpace(b.String())
}
