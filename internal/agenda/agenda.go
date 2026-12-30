// SPDX-License-Identifier: GPL-3.0-or-later

// Package agenda : agenda partagé de la famille, vue semaine et vue mois.
// Chaque événement concerne un ou plusieurs membres (pastilles à leur
// couleur) ou toute la famille. Répétition possible chaque semaine (sport,
// musique) ou chaque année (anniversaires).
//
// Droits : tout le monde crée ; on modifie ses propres événements (un
// parent modifie tout) ; seuls les parents suppriment.
package agenda

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/dehors"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Agenda.
type Module struct {
	a *appli.App
	// aujourdhui : occurrences du jour, gardées le temps d'une requête
	// (l'accueil les demande deux fois : tuile et bloc).
	aujourdhui appli.MemoRequete[[]Occurrence]
	// Agendas externes (.ics) : client qui refuse les adresses internes,
	// et verrou pour ne pas lancer deux relectures en même temps.
	clientICS *http.Client
	relecture sync.Mutex
}

// evenementsMax : événements par famille.
const evenementsMax = 20000

// contactsMax : contacts cités par un événement.
const contactsMax = 10

// idsMax : au-delà, on ne passe plus la liste des événements à SQLite
// (nombre de paramètres) : on lit ceux de toute la famille.
const idsMax = 500

const mod = "agenda"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a, clientICS: dehors.Client(icsPermettreLocal, icsDelai)}
	a.Route("GET /agenda", mod, appli.Membre, m.page)
	a.Route("GET /agenda/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /agenda/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("GET /agenda/calendrier", mod, appli.Membre, m.pageCalendrier)
	a.Route("POST /agenda/calendrier", mod, appli.Membre, m.creerLien)
	a.Route("POST /agenda/calendrier/couper", mod, appli.Membre, m.couperLien)
	// Agendas externes (.ics de l'école…) : réservés aux parents.
	a.Route("GET /agenda/abonnements", mod, appli.Parent, m.pageAbonnements)
	a.Route("POST /agenda/abonnements", mod, appli.Parent, m.creerAbonnement)
	a.Route("POST /agenda/abonnements/{id}/relire", mod, appli.Parent, m.relireAbonnement)
	a.Route("POST /agenda/abonnements/{id}/supprimer", mod, appli.Parent, m.supprimerAbonnement)
	a.Route("POST /agenda/vacances", mod, appli.Parent, m.reglerVacances)
	a.AjouterMinute(m.relireEnFond)
	a.AjouterMention(mod, m.mentions)
	a.AjouterConges(m.conges)
	a.AjouterDemain(mod, 2, m.demain)
	a.AjouterProgramme(mod, m.programme)
	// « Paul en déplacement du 12 au 15 » (absences.go).
	a.Route("GET /agenda/absences", mod, appli.Membre, m.pageAbsences)
	a.Route("POST /agenda/absences", mod, appli.Membre, m.creerAbsence)
	a.Route("POST /agenda/absences/{id}/supprimer", mod, appli.Membre, m.supprimerAbsence)
	// Garde alternée (garde.go).
	a.Route("POST /agenda/garde", mod, appli.Parent, m.noterGarde)
	a.Route("POST /agenda/garde/{membre}/echanger", mod, appli.Parent, m.echangerSemaine)
	a.Route("POST /agenda/garde/{membre}/supprimer", mod, appli.Parent, m.supprimerGarde)
	// Flux iCalendar : sans session, le lien secret suffit.
	a.Mux.HandleFunc("GET /ical/{jeton}", m.flux)
	a.Route("POST /agenda", mod, appli.Membre, m.creer)
	a.Route("POST /agenda/rapide", mod, appli.Membre, m.ajoutRapide)
	a.Route("GET /agenda/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /agenda/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /agenda/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("POST /agenda/{id}/sauter", mod, appli.Membre, m.sauter)
	a.Route("POST /agenda/{id}/retablir", mod, appli.Membre, m.retablir)
	a.Route("POST /agenda/{id}/fois", mod, appli.Membre, m.modifierFois)
	a.Route("POST /agenda/{id}/conducteur", mod, appli.Membre, m.conducteurFois)
	// Rappel juste avant (15 min, 1 h, la veille à 18 h) : vérifié chaque minute.
	a.AjouterMinute(m.envoyerRappelsAvant)
	a.AjouterJour(m.menage)
	// « Qui emmène ? » : un membre qui quitte la famille n'emmène plus personne.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		lui := sql.NullInt64{Int64: membre, Valid: true}
		if err := q.LibererConducteurFois(ctx, lui); err != nil {
			return err
		}
		if err := q.SupprimerAbsencesMembre(ctx, donnees.SupprimerAbsencesMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		if _, err := q.SupprimerGarde(ctx, donnees.SupprimerGardeParams{MembreID: membre, FamilleID: famille}); err != nil {
			return err
		}
		return q.LibererConducteur(ctx, donnees.LibererConducteurParams{FamilleID: famille, ConducteurID: lui})
	})

	a.AjouterFuseau(changerFuseau)
	a.AjouterCorbeille(appli.GenreCorbeille{Cle: mod, Emoji: "🗓️", Nom: "Événement", Module: mod, Table: "evenements", Max: evenementsMax,
		Parties: []appli.PartieCorbeille{
			{Table: "evenements_membres", Colonne: "evenement_id", De: "evenements"},
			{Table: "evenements_contacts", Colonne: "evenement_id", De: "evenements"},
			{Table: "evenements_exceptions", Colonne: "evenement_id", De: "evenements"},
			{Table: "evenements_conducteurs", Colonne: "evenement_id", De: "evenements"},
			// Rappels déjà partis : ils ne repartent pas après la remise.
			{Table: "evenements_rappels", Colonne: "evenement_id", De: "evenements"},
		},
		Voir:    func(c *appli.Contexte) bool { return c.Voit(mod) },
		URL:     func(id int64) string { return "/agenda/" + strconv.FormatInt(id, 10) },
		Recaler: recalerUn,
		Remis: func(ctx context.Context, q *donnees.Queries, famille, id int64) error {
			if err := q.OublierConducteursPartis(ctx, id); err != nil {
				return err
			}
			return q.OublierConducteurParti(ctx, donnees.OublierConducteurPartiParams{ID: id, FamilleID: famille})
		}})

	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterSemaine(mod, 1, m.semaine)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: -1, Rendre: m.blocAccueil})
	a.AjouterTableau(appli.BlocAccueil{Module: mod, Ordre: 1, Rendre: m.blocTableau})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🗓️", Texte: "Un événement", URL: "/agenda/nouveau"})
	a.AjouterPartage(appli.Partage{Module: mod, Emoji: "🗓️", Texte: "À l'agenda", URL: "/agenda/nouveau"})
}

// Occurrence : un événement à une date (un événement répété en a plusieurs).
// Pour une fois modifiée (« Modifier cette fois seulement »), Evt porte le
// titre, le lieu et la journée de cette fois.
type Occurrence struct {
	Evt      donnees.Evenement
	Debut    time.Time
	Fin      time.Time
	Membres  []*donnees.Membre // vide : toute la famille (ou Partis)
	Partis   bool              // tous ses participants ont quitté la famille
	Contacts []ContactEvt      // contacts du carnet cités (dentiste, Léo…)
	Jour     string            // événement qui revient : date d'origine de cette fois
	Modifiee bool              // fois modifiée (date, heure, lieu ou titre)
	// Conducteur : « Qui emmène ? » (nil : personne de choisi).
	Conducteur *donnees.Membre
	// AutreConducteur : choisi pour cette fois seulement.
	AutreConducteur bool
	// Vu : le jour où elle est montrée (minuit), quand elle en touche
	// plusieurs (voir duJour) ; zéro : sans jour précis.
	Vu time.Time
}

// ContactEvt : un contact cité par un événement.
type ContactEvt struct {
	ID       int64
	Nom, Tel string
}

// Lien : la fiche de l'événement ; pour un événement qui revient, avec la
// date de cette fois-ci (retour à la bonne semaine, « annuler cette fois »).
func (o Occurrence) Lien() string {
	u := "/agenda/" + strconv.FormatInt(o.Evt.ID, 10)
	switch {
	case o.Jour != "":
		u += "?jour=" + o.Jour // une fois déplacée garde sa date d'origine
	case o.Evt.Repetition != "":
		u += "?jour=" + repetition.CleJour(o.Debut)
	}
	return u
}

// Heure : « 10:00 », « Journée ». Commencée la veille (réveillon) : « Jusqu'à
// 03:00 », pas l'heure d'hier.
func (o Occurrence) Heure() string {
	if o.Evt.Journee == 1 {
		return "Journée"
	}
	if o.Debut.Before(o.Vu) {
		if !o.Fin.Before(o.Vu.AddDate(0, 0, 1)) {
			return "Journée"
		}
		return "Jusqu'à " + o.Fin.Format("15:04")
	}
	return o.Debut.Format("15:04")
}

// HeureFin : « 11:30 » (vide pour un événement d'une journée, ou s'il finit
// un autre jour que le lendemain).
func (o Occurrence) HeureFin() string {
	if o.Evt.Journee == 1 || o.Fin.Equal(o.Debut) || o.Debut.Before(o.Vu) || !o.Vu.IsZero() && o.Fin.Sub(o.Debut) >= 24*time.Hour {
		return ""
	}
	return o.Fin.Format("15:04")
}

// chevauche : l'occurrence touche-t-elle la période [debut, fin[ ?
func chevauche(d, f, debut, fin time.Time) bool {
	return d.Before(fin) && (f.After(debut) || !d.Before(debut))
}

// carnetActif : un module montre-t-il le carnet (contacts cités) ?
func carnetActif(c *appli.Contexte) bool { return c.Actif("contacts") || c.Actif("adresses") }

// contactsParEvenement : les contacts cités par ces événements (ids déjà
// vérifiés : ils viennent d'une requête filtrée par famille).
func (m *Module) contactsParEvenement(ctx context.Context, c *appli.Contexte, ids []int64) (map[int64][]ContactEvt, error) {
	out := map[int64][]ContactEvt{}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > idsMax {
		l, err := m.a.Q.ContactsEvenementsFamille(ctx, c.Famille.ID)
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			out[x.EvenementID] = append(out[x.EvenementID], ContactEvt{ID: x.ID, Nom: x.Nom, Tel: contacts.LienTel(x.Telephone)})
		}
		return out, nil
	}
	l, err := m.a.Q.ContactsDesEvenements(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		out[x.EvenementID] = append(out[x.EvenementID], ContactEvt{ID: x.ID, Nom: x.Nom, Tel: contacts.LienTel(x.Telephone)})
	}
	return out, nil
}

// participants : les membres concernés par ces événements (même règle).
func (m *Module) participants(ctx context.Context, c *appli.Contexte, ids []int64) ([]donnees.EvenementsMembre, error) {
	switch {
	case len(ids) == 0:
		return nil, nil
	case len(ids) > idsMax:
		return m.a.Q.ParticipantsDeFamille(ctx, c.Famille.ID)
	}
	return m.a.Q.ParticipantsDesEvenements(ctx, ids)
}

// Occurrences : les occurrences de la période [debut, fin[, triées.
func (m *Module) Occurrences(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]Occurrence, error) {
	// Un événement répété dont la fin de répétition est passée n'est plus lu.
	// Marge d'un an : une occurrence de plusieurs jours commencée avant la
	// fin peut encore toucher la période (deplier fait le tri exact).
	evts, err := m.a.Q.EvenementsPeriode(ctx, donnees.EvenementsPeriodeParams{FamilleID: c.Famille.ID, FinPeriode: fin.Unix(),
		DebutPeriode: debut.Unix(), JourMin: repetition.CleJour(debut.AddDate(-1, 0, -1))})
	if err != nil {
		return nil, err
	}
	// Les fois de la période (annulées en moins, modifiées à leur nouvelle date).
	lf, err := m.lesFois(ctx, c.Famille.ID, c.Lieu, debut, fin, evts, nil)
	if err != nil {
		return nil, err
	}
	// Participants et contacts : seulement ceux des événements montrés.
	var ids []int64
	vus := map[int64]bool{}
	for _, f := range lf {
		if !vus[f.evt.ID] {
			vus[f.evt.ID] = true
			ids = append(ids, f.evt.ID)
		}
	}
	parts, err := m.participants(ctx, c, ids)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	parEvt, avecMembres := map[int64][]*donnees.Membre{}, map[int64]bool{}
	for _, p := range parts {
		avecMembres[p.EvenementID] = true
		if mb := parID[p.MembreID]; mb != nil {
			parEvt[p.EvenementID] = append(parEvt[p.EvenementID], mb)
		}
	}
	// Contacts cités : seulement si un module montre le carnet.
	cites := map[int64][]ContactEvt{}
	if carnetActif(c) {
		if cites, err = m.contactsParEvenement(ctx, c, ids); err != nil {
			return nil, err
		}
	}
	var out []Occurrence
	for _, f := range lf {
		o := Occurrence{Evt: f.evt, Debut: f.debut, Fin: f.fin, Membres: parEvt[f.evt.ID], Contacts: cites[f.evt.ID],
			Jour: f.jour, Modifiee: f.modifiee, AutreConducteur: f.autreConducteur}
		o.Partis = avecMembres[f.evt.ID] && len(o.Membres) == 0
		if f.evt.ConducteurID.Valid {
			o.Conducteur = parID[f.evt.ConducteurID.Int64] // nil s'il a quitté la famille
		}
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Evt.Journee != out[j].Evt.Journee {
			return out[i].Evt.Journee == 1 // les journées entières d'abord
		}
		return out[i].Debut.Before(out[j].Debut)
	})
	return out, nil
}

// sansPartis : sans les événements de ceux qui ont quitté la famille. Ils ne
// se voient que dans l'agenda : ni accueil, ni résumés, ni baby-sitter.
func sansPartis(occ []Occurrence) []Occurrence {
	return slices.DeleteFunc(occ, func(o Occurrence) bool { return o.Partis })
}

// desPartis : les mêmes, par numéro, pour ce qui part des événements sans
// leurs participants (rappels, « À venir », lien du téléphone).
func (m *Module) desPartis(ctx context.Context, famille int64) (map[int64]bool, error) {
	l, err := m.a.Q.EvenementsDesPartis(ctx, famille)
	out := make(map[int64]bool, len(l))
	for _, id := range l {
		out[id] = true
	}
	return out, err
}

// minuit : le jour t à 00:00.
func minuit(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// duJour : occurrences qui touchent le jour j.
func duJour(occ []Occurrence, j time.Time) []Occurrence {
	var out []Occurrence
	fin := j.AddDate(0, 0, 1)
	for _, o := range occ {
		if chevauche(o.Debut, o.Fin, j, fin) {
			o.Vu = j
			out = append(out, o)
		}
	}
	return out
}

// Jour : une case de la vue (semaine ou mois).
type Jour struct {
	Date        time.Time
	Cle         string // 2026-11-22
	Titre       string // « Lundi 16 »
	Aujourdhui  bool
	Passe       bool // jour passé de la semaine en cours (replié sur téléphone)
	DansMois    bool
	Occurrences []Occurrence
	Plus        int                 // vue mois : événements non montrés
	Elements    []appli.ElementJour // tâches du jour (en petit)
	Ferie       string              // « Noël »
	Vacances    string              // « Vacances de Noël »
	Absents     []absent            // « 🧳 sans Paul »
}

type vueAgenda struct {
	Vue        string // semaine | mois
	Titre      string // « Semaine du 16 au 22 novembre », « Novembre 2026 »
	Precedent  string // date (2006-01-02) de la période précédente
	Suivant    string
	Jours      []Jour // semaine : 7 jours ; mois : 5 ou 6 semaines de 7 jours
	Choisi     *Jour  // vue mois : le jour touché
	NomsJours  []string
	Aujourdhui string
	Ref        string // date de référence de la période affichée
	Taches     string // tous | moi | non : tâches montrées sous les événements
	AvecTaches bool   // le module Tâches est activé (le filtre est proposé)
	Passes     string // « Lundi 21 au samedi 26 : passés » (semaine en cours)
	Ailleurs   bool   // une autre période ou un autre jour : lien « Aujourd'hui »
}

// filtreTaches : réglage « tâches dans l'agenda », gardé par le navigateur.
func (m *Module) filtreTaches(w http.ResponseWriter, r *http.Request) string {
	if v := r.URL.Query().Get("taches"); v == "tous" || v == "moi" || v == "non" {
		if w != nil {
			m.a.PoserPreference(w, "agenda_taches", v)
		}
		return v
	}
	if v := m.a.LirePreference(r, "agenda_taches"); v == "moi" || v == "non" {
		return v
	}
	return "tous"
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, r *http.Request, taches string) (*vueAgenda, error) {
	q := r.URL.Query()
	maintenant := c.Maintenant()
	aujourdhui := minuit(maintenant)
	ref := aujourdhui
	if d, err := time.ParseInLocation("2006-01-02", q.Get("date"), c.Lieu); err == nil {
		ref = d
	}
	v := &vueAgenda{Vue: "semaine", NomsJours: repetition.NomsJours[1:], Aujourdhui: repetition.CleJour(aujourdhui),
		Taches: taches, AvecTaches: c.Actif("taches")}
	if q.Get("vue") == "mois" {
		v.Vue = "mois"
	}
	v.Ref = repetition.CleJour(ref)
	var debut, fin time.Time
	if v.Vue == "semaine" {
		debut = repetition.Lundi(ref)
		fin = debut.AddDate(0, 0, 7)
		dimanche := fin.AddDate(0, 0, -1)
		if debut.Month() == dimanche.Month() {
			v.Titre = fmt.Sprintf("Du %s au %s %s", appli.QuantiemeFR(debut), appli.QuantiemeFR(dimanche), appli.MoisFR(dimanche.Month()))
		} else {
			v.Titre = fmt.Sprintf("Du %s %s au %s %s", appli.QuantiemeFR(debut), appli.MoisFR(debut.Month()), appli.QuantiemeFR(dimanche), appli.MoisFR(dimanche.Month()))
		}
		v.Precedent = repetition.CleJour(debut.AddDate(0, 0, -7))
		v.Suivant = repetition.CleJour(fin)
	} else {
		premier := time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, c.Lieu)
		debut = repetition.Lundi(premier)
		dernier := premier.AddDate(0, 1, -1)
		fin = repetition.Lundi(dernier).AddDate(0, 0, 7)
		mois := appli.MoisFR(premier.Month())
		v.Titre = strings.ToUpper(mois[:1]) + mois[1:] + " " + strconv.Itoa(premier.Year()) // les mois commencent par une lettre sans accent
		v.Precedent = repetition.CleJour(premier.AddDate(0, -1, 0))
		v.Suivant = repetition.CleJour(premier.AddDate(0, 1, 0))
	}
	occ, err := m.Occurrences(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	// Tâches (et autres éléments discrets) par jour, selon le filtre.
	elements := map[string][]appli.ElementJour{}
	if taches != "non" {
		for _, e := range m.a.ElementsCalendrier(ctx, c, debut, fin) {
			if taches == "moi" && (e.Membre != nil && e.Membre.ID != c.Membre.ID || e.PourParents && !c.EstParent()) {
				continue
			}
			elements[e.Jour] = append(elements[e.Jour], e)
		}
	}
	// Vacances : pas au-delà de trois mois en arrière, comme les agendas
	// externes (les plus anciennes ne servent qu'au tour des covoiturages).
	depuis := debut
	if d := aujourdhui.AddDate(0, -icsMoisAvant, 0); d.After(depuis) {
		depuis = d
	}
	vacances, err := m.vacances(ctx, c, depuis, fin)
	if err != nil {
		return nil, err
	}
	absences, err := m.a.AbsencesDepuis(ctx, c.Famille.ID, repetition.CleJour(debut))
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	// La semaine en cours ? (Pas de repli dans la vue du mois.)
	enCours := v.Vue == "semaine" && !aujourdhui.Before(debut) && aujourdhui.Before(fin)
	choisi := q.Get("jour")
	if choisi == "" {
		choisi = v.Aujourdhui
	}
	for j := debut; j.Before(fin); j = j.AddDate(0, 0, 1) {
		cle := repetition.CleJour(j)
		jour := Jour{Date: j, Cle: cle, Titre: appli.TitreJour(j), Aujourdhui: j.Equal(aujourdhui),
			DansMois: v.Vue == "semaine" || j.Month() == ref.Month(), Occurrences: duJour(occ, j), Elements: elements[cle],
			Ferie: Ferie(j, c.Famille.Feries), Vacances: vacances[cle], Absents: absents(c, absences.Du(cle), parID)}
		jour.Passe = enCours && j.Before(aujourdhui)
		v.Jours = append(v.Jours, jour)
	}
	if n := int(aujourdhui.Weekday()+6) % 7; enCours && n > 0 { // n : jours passés depuis lundi
		v.Passes = v.Jours[0].Titre + " : passé"
		if n > 1 {
			v.Passes = v.Jours[0].Titre + " au " + appli.Minuscule(v.Jours[n-1].Titre) + " : passés"
		}
	}
	if v.Vue == "mois" {
		for i := range v.Jours {
			if v.Jours[i].Cle == choisi && v.Jours[i].DansMois {
				copie := v.Jours[i]
				v.Choisi = &copie
			}
			if n := len(v.Jours[i].Occurrences); n > 3 {
				v.Jours[i].Plus = n - 3
				v.Jours[i].Occurrences = v.Jours[i].Occurrences[:3]
			}
		}
	}
	v.Ailleurs = !enCours && (v.Choisi == nil || !v.Choisi.Aujourdhui)
	return v, nil
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c, r, m.filtreTaches(w, r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "agenda/agenda", "Agenda", mod, v)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c, r, m.filtreTaches(nil, r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "agenda/agenda", "agenda", v)
}

// formEvt : données du formulaire.
type formEvt struct {
	Nouveau    bool
	Modifiable bool
	Evt        donnees.Evenement
	Date       string
	DateFin    string
	HeureDebut string
	HeureFin   string
	Membres    []donnees.Membre
	Choisis    map[int64]bool
	Partis     bool // concerne aussi quelqu'un qui a quitté la famille
	Choix      []ChoixRepetition
	Regle      regle  // répétition actuelle (cases des jours)
	TexteRep   string // « Chaque 2e mardi du mois »
	Semaine    []caseJour
	Contacts   []donnees.ContactsChoixAgendaRow // carnet (liste de choix : nom et métier)
	Cites      map[int64]bool                   // contacts cités par l'événement
	ContactsEv []ContactEvt
	Jour       string // événement qui revient, ouvert depuis une de ses dates (2026-12-01)
	JourTitre  string // « Mardi 1er décembre »
	Retour     string // date de la semaine où revenir
	Annulees   []jourAnnule
	Fois       *formFois         // « Modifier cette fois seulement » (ouvert depuis une date)
	ChoixAvant []ChoixRepetition // rappel juste avant
	Adultes    []donnees.Membre  // « Qui emmène ? » : les parents
	Conduit    *choixConducteur  // « Qui emmène cette fois ? » (ouvert depuis une date)
	Externe    string            // nom de l'agenda externe d'où il vient (lecture seule)
}

// adultes : les membres qui peuvent emmener (les parents).
func adultes(membres []donnees.Membre) []donnees.Membre {
	var out []donnees.Membre
	for _, mb := range membres {
		if mb.Role == appli.RoleParent {
			out = append(out, mb)
		}
	}
	return out
}

// jourAnnule : une fois annulée ou modifiée d'un événement qui revient.
type jourAnnule struct {
	Cle, Titre string
	Nouvelle   string // fois modifiée : « mercredi 25 novembre à 18 h 00 »
	Modifiee   bool
}

// caseJour : une case « lun … dim » de la répétition « certains jours ».
type caseJour struct {
	N     int
	Nom   string
	Coche bool
}

func (m *Module) evenement(r *http.Request, c *appli.Contexte) (donnees.Evenement, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Evenement{}, sql.ErrNoRows
	}
	return m.a.Q.EvenementParID(r.Context(), donnees.EvenementParIDParams{ID: id, FamilleID: c.Famille.ID})
}

func modifiable(c *appli.Contexte, e donnees.Evenement) bool {
	if e.AbonnementID.Valid {
		return false // vient d'un agenda externe : lecture seule
	}
	return appli.PeutModifier(c, e.CreePar.Int64, e.CreePar.Valid)
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	f := &formEvt{Nouveau: r.PathValue("id") == "", Modifiable: true, Choisis: map[int64]bool{}, Choix: Choix, Cites: map[int64]bool{},
		ChoixAvant: ChoixRappelAvant}
	var err error
	if carnetActif(c) {
		if f.Contacts, err = m.a.Q.ContactsChoixAgenda(ctx, c.Famille.ID); err != nil {
			m.a.Journal.Warn("agenda : carnet illisible", "erreur", err) // le formulaire marche sans
		}
	}
	if f.Membres, err = m.a.Membres(ctx, c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.Adultes = adultes(f.Membres)
	if f.Nouveau {
		jour := minuit(c.Maintenant())
		if d, err := time.ParseInLocation("2006-01-02", r.URL.Query().Get("date"), c.Lieu); err == nil {
			jour = d
		}
		f.Date, f.DateFin, f.HeureDebut, f.HeureFin = repetition.CleJour(jour), repetition.CleJour(jour), "", ""
		// Venu de « Partager » : titre et note préremplis.
		f.Evt.Titre, f.Evt.Note = appli.LirePrerempli(r, 80, 500)
	} else {
		e, err := m.evenement(r, c)
		if err != nil {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Événement introuvable", "Cet événement n'existe plus.")
			return
		}
		f.Evt, f.Modifiable = e, modifiable(c, e)
		f.Externe = m.nomAbonnement(ctx, c, e)
		f.Regle, f.TexteRep = lireRegle(e.Repetition), TexteRepetition(e, c.Lieu)
		if f.Contacts != nil {
			cites, err := m.contactsParEvenement(ctx, c, []int64{e.ID})
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			f.ContactsEv = cites[e.ID]
			for _, x := range f.ContactsEv {
				f.Cites[x.ID] = true
			}
		}
		d, fin := c.Heure(e.Debut), c.Heure(e.Fin)
		f.Date, f.DateFin = repetition.CleJour(d), repetition.CleJour(fin)
		if e.Journee == 0 {
			f.HeureDebut, f.HeureFin = d.Format("15:04"), fin.Format("15:04")
		}
		parts, err := m.participants(ctx, c, []int64{e.ID})
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		parID := appli.MembresParID(f.Membres)
		for _, p := range parts {
			f.Choisis[p.MembreID] = true
			f.Partis = f.Partis || parID[p.MembreID] == nil
		}
		if e.Repetition != "" {
			lignes, err := m.a.Q.ExceptionsEvenement(ctx, e.ID)
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			auj := minuit(c.Maintenant())
			for _, x := range lignes {
				d, err := time.ParseInLocation("2006-01-02", x.Jour, c.Lieu)
				if err != nil {
					continue
				}
				ja := jourAnnule{Cle: x.Jour, Titre: appli.DateLongue(d)}
				if x.Modifiee == 1 {
					fm, ok := foisModifiee(e, c.Lieu, ligneModifiee{Jour: x.Jour, NouveauDebut: x.NouveauDebut, NouveauFin: x.NouveauFin,
						NouvelleJournee: x.NouvelleJournee, NouveauTitre: x.NouveauTitre, NouveauLieu: x.NouveauLieu})
					if !ok {
						continue // n'est plus une fois de l'événement
					}
					ja.Modifiee, ja.Nouvelle = true, texteFois(fm)
					if fm.debut.Before(auj) && d.Before(auj) {
						continue
					}
				} else if _, ok := foisDu(e, c.Lieu, x.Jour); !ok || d.Before(auj) {
					continue // passée, ou n'est plus une fois de l'événement
				}
				f.Annulees = append(f.Annulees, ja)
			}
			if j, err := time.ParseInLocation("2006-01-02", r.URL.Query().Get("jour"), c.Lieu); err == nil {
				f.Jour, f.JourTitre = repetition.CleJour(j), appli.DateLongue(j)
				if f.Fois = preparerFois(e, c.Lieu, f.Jour, lignes); f.Fois != nil {
					if f.Conduit, err = m.lireConducteurFois(ctx, e, f.Jour); err != nil {
						m.a.ErreurInterne(w, r, err)
						return
					}
				}
			}
		}
	}
	f.Retour = f.Date
	if f.Jour != "" {
		f.Retour = f.Jour
	}
	for i := 1; i <= 7; i++ {
		f.Semaine = append(f.Semaine, caseJour{N: i, Nom: repetition.NomsJours[i], Coche: f.Regle.Jours[i]})
	}
	titre := "Nouvel événement"
	if !f.Nouveau {
		titre = f.Evt.Titre
	}
	m.a.Afficher(w, r, c, "agenda/evenement", titre, mod, f)
}

// saisie : un événement lu dans le formulaire.
type saisie struct {
	titre, lieu, note, repetition string
	repetitionFin                 string
	debut, fin                    time.Time
	journee                       bool
	rappel                        bool
	rappelAvant                   string // '', 15min, 1h, veille
	membres                       []int64
	sansPartis                    bool // ne plus compter l'ancien membre
	contacts                      []int64
	conducteur                    sql.NullInt64 // « Qui emmène ? » (un parent)
	// carnet : le formulaire proposait-il les contacts ? Sinon (carnet
	// désactivé) les contacts déjà cités ne sont pas touchés.
	carnet bool
}

func (m *Module) lire(r *http.Request, c *appli.Contexte) (saisie, string) {
	if err := r.ParseForm(); err != nil {
		return saisie{}, "Formulaire invalide."
	}
	return m.lireValeurs(r.Context(), r.PostForm, c)
}

// lireValeurs : contrôle les champs d'un événement (formulaire, ajout rapide).
func (m *Module) lireValeurs(ctx context.Context, f url.Values, c *appli.Contexte) (saisie, string) {
	var s saisie
	s.titre = strings.TrimSpace(f.Get("titre"))
	s.lieu = strings.TrimSpace(f.Get("lieu"))
	s.note = strings.TrimSpace(f.Get("note"))
	s.rappel = f.Get("rappel") == "1"
	s.rappelAvant = f.Get("rappel_avant")
	if !rappelAvantValide(s.rappelAvant) {
		return s, "Rappel juste avant invalide."
	}
	if n := utf8.RuneCountInString(s.titre); n < 1 || n > 80 {
		return s, "Le titre doit faire entre 1 et 80 caractères."
	}
	if utf8.RuneCountInString(s.lieu) > 80 || utf8.RuneCountInString(s.note) > 500 {
		return s, "Lieu (80 caractères) ou note (500) trop long."
	}
	rg := lireRegle(f.Get("repetition"))
	if rg.Type == "jours" {
		for i := 1; i <= 7; i++ {
			rg.Jours[i] = f.Get("rjour"+strconv.Itoa(i)) == "1"
		}
		if rg.String() == "jours:" {
			return s, "Cochez au moins un jour de la semaine."
		}
	}
	s.repetition = rg.String()
	jour, err := time.ParseInLocation("2006-01-02", f.Get("date"), c.Lieu)
	if err != nil || jour.Year() < 1900 || jour.Year() > 2200 {
		return s, "Date invalide."
	}
	jourFin := jour
	if f.Get("date_fin") != "" {
		if jourFin, err = time.ParseInLocation("2006-01-02", f.Get("date_fin"), c.Lieu); err != nil || jourFin.Before(jour) {
			return s, "La date de fin doit être après le début."
		}
	}
	if s.repetition != "" && f.Get("repetition_fin") != "" {
		rf, err := time.ParseInLocation("2006-01-02", f.Get("repetition_fin"), c.Lieu)
		if err != nil || rf.Before(jour) {
			return s, "La fin de la répétition doit être après la date de l'événement."
		}
		s.repetitionFin = repetition.CleJour(rf)
	}
	s.journee = f.Get("journee") == "1" || f.Get("heure_debut") == ""
	if s.journee {
		s.debut = jour
		s.fin = jourFin.AddDate(0, 0, 1).Add(-time.Second)
	} else {
		hd, err1 := time.Parse("15:04", f.Get("heure_debut"))
		s.debut = time.Date(jour.Year(), jour.Month(), jour.Day(), hd.Hour(), hd.Minute(), 0, 0, c.Lieu)
		// Sans heure de fin : une heure, le dernier jour choisi.
		s.fin = time.Date(jourFin.Year(), jourFin.Month(), jourFin.Day(), hd.Hour(), hd.Minute(), 0, 0, c.Lieu).Add(time.Hour)
		var err2 error
		if f.Get("heure_fin") != "" {
			var hf time.Time
			hf, err2 = time.Parse("15:04", f.Get("heure_fin"))
			s.fin = time.Date(jourFin.Year(), jourFin.Month(), jourFin.Day(), hf.Hour(), hf.Minute(), 0, 0, c.Lieu)
		}
		if err1 != nil || err2 != nil {
			return s, "Heure invalide."
		}
		if s.fin.Before(s.debut) {
			return s, "La fin doit être après le début."
		}
	}
	if s.journee && s.rappelAvant != "" && s.rappelAvant != rappelVeille {
		return s, "Sans heure (toute la journée), le rappel juste avant ne peut être que « la veille à 18 h »."
	}
	if jourFin.Year() > 2200 {
		return s, "Date de fin invalide."
	}
	// Un événement répété ne dure pas plus longtemps que l'écart entre deux
	// répétitions (sinon il se chevauche lui-même à l'infini). Une heure de
	// marge : le jour du passage à l'heure d'hiver dure 25 h.
	if max := dureeMax(rg.Type) + time.Hour; s.repetition != "" && s.fin.Sub(s.debut) > max {
		return s, "Un événement qui revient ne peut pas durer plus longtemps que l'écart entre deux fois."
	}
	// « Certains jours », fin avant le premier jour coché : l'événement
	// n'aurait jamais lieu.
	if s.repetitionFin != "" && len(premieresFois(donnees.Evenement{Debut: s.debut.Unix(), Fin: s.fin.Unix(), Journee: bool01(s.journee),
		Repetition: s.repetition, RepetitionFin: s.repetitionFin}, c.Lieu)) == 0 {
		return s, "Aucun des jours cochés ne tombe avant la fin de la répétition."
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return s, "Erreur interne."
	}
	for _, mb := range membres {
		if f.Get("membre_"+strconv.FormatInt(mb.ID, 10)) == "1" {
			s.membres = append(s.membres, mb.ID)
		}
	}
	s.sansPartis = f.Get("sans_partis") == "1"
	// « Qui emmène ? » : vide (personne) ou un parent actif de la famille.
	if v := f.Get("conducteur"); v != "" {
		id, _ := strconv.ParseInt(v, 10, 64)
		for _, mb := range adultes(membres) {
			if mb.ID == id {
				s.conducteur = sql.NullInt64{Int64: id, Valid: true}
			}
		}
		if !s.conducteur.Valid {
			return s, "« Qui emmène ? » : choisissez un parent de la famille."
		}
	}
	// Contacts cités : seulement ceux de la famille, 10 au plus. La liste
	// reçue est bornée AVANT la boucle (une requête par valeur).
	s.carnet = carnetActif(c)
	if len(f["contacts"]) > contactsMax {
		return s, fmt.Sprintf("%d contacts au plus par événement.", contactsMax)
	}
	if s.carnet {
		vus := map[int64]bool{}
		for _, v := range f["contacts"] {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil || id <= 0 || vus[id] {
				continue
			}
			vus[id] = true
			if _, err := m.a.Q.ContactParID(ctx, donnees.ContactParIDParams{ID: id, FamilleID: c.Famille.ID}); err == nil {
				s.contacts = append(s.contacts, id)
			}
		}
	}
	return s, ""
}

// errAgendaPlein : plafond d'événements atteint.
var errAgendaPlein = errors.New("agenda plein")

func bool01(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func enregistrerContacts(ctx context.Context, q *donnees.Queries, evt int64, contacts []int64) error {
	if err := q.ViderContactsEvenement(ctx, evt); err != nil {
		return err
	}
	for _, id := range contacts {
		if err := q.AjouterContactEvenement(ctx, donnees.AjouterContactEvenementParams{EvenementID: evt, ContactID: id}); err != nil {
			return err
		}
	}
	return nil
}

// enregistrerMembres : les participants choisis. Un ancien membre reste noté,
// sauf demande : sans lui, l'événement deviendrait « toute la famille » sans
// le dire.
func (m *Module) enregistrerMembres(ctx context.Context, q *donnees.Queries, evt int64, s saisie) error {
	if err := q.ViderParticipants(ctx, donnees.ViderParticipantsParams{EvenementID: evt, Partis: bool01(s.sansPartis)}); err != nil {
		return err
	}
	for _, id := range s.membres {
		if err := q.AjouterParticipant(ctx, donnees.AjouterParticipantParams{EvenementID: evt, MembreID: id}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	s, msg := m.lire(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	m.ajouter(w, r, c, s, "Événement ajouté ✓")
}

// ajouter enregistre un nouvel événement, l'annonce et montre son jour.
func (m *Module) ajouter(w http.ResponseWriter, r *http.Request, c *appli.Contexte, s saisie, bilan string) {
	ctx := r.Context()
	var e donnees.Evenement
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.CompterEvenements(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		if n >= evenementsMax {
			return errAgendaPlein
		}
		e, err = q.CreerEvenement(ctx, donnees.CreerEvenementParams{
			FamilleID: c.Famille.ID, Titre: s.titre, Lieu: s.lieu, Note: s.note, Debut: s.debut.Unix(), Fin: s.fin.Unix(),
			Journee: bool01(s.journee), Repetition: s.repetition, RepetitionFin: s.repetitionFin, Rappel: bool01(s.rappel), RappelAvant: s.rappelAvant, ConducteurID: s.conducteur, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix(),
		})
		if err != nil {
			return err
		}
		if err := m.enregistrerMembres(ctx, q, e.ID, s); err != nil {
			return err
		}
		return enregistrerContacts(ctx, q, e.ID, s.contacts)
	})
	if errors.Is(err, errAgendaPlein) {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("L'agenda est plein (%d événements) : demandez à un parent d'en supprimer.", evenementsMax))
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Le jour de la première vraie fois (« certains jours » : la date choisie
	// n'est peut-être pas un jour coché).
	premiere := premiereFois(e, c.Lieu)
	quand := strings.ToLower(appli.TitreJour(premiere))
	// Pour certains membres seulement : eux seuls sont notifiés.
	// Toucher la notification ouvre l'agenda au jour de l'événement.
	m.a.PublierLien(c, mod, fmt.Sprintf("%s a ajouté « %s » (%s) 🗓️", c.Membre.Nom, e.Titre, quand),
		"/agenda?date="+repetition.CleJour(premiere), s.membres)
	m.a.Flash(w, bilan)
	m.a.Rediriger(w, r, "/agenda?date="+repetition.CleJour(premiere))
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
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
	s, msg := m.lire(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ModifierEvenement(ctx, donnees.ModifierEvenementParams{
			Titre: s.titre, Lieu: s.lieu, Note: s.note, Debut: s.debut.Unix(), Fin: s.fin.Unix(),
			Journee: bool01(s.journee), Repetition: s.repetition, RepetitionFin: s.repetitionFin, Rappel: bool01(s.rappel), RappelAvant: s.rappelAvant, ConducteurID: s.conducteur, ID: e.ID, FamilleID: c.Famille.ID,
		}); err != nil {
			return err
		}
		if err := m.enregistrerMembres(ctx, q, e.ID, s); err != nil {
			return err
		}
		apres := e
		apres.Debut, apres.Fin, apres.Journee, apres.Repetition, apres.RepetitionFin = s.debut.Unix(), s.fin.Unix(), bool01(s.journee), s.repetition, s.repetitionFin
		if err := suivreSerie(ctx, q, e, apres, c.Lieu); err != nil {
			return err
		}
		// Plus de répétition : les fois annulées ou modifiées n'ont plus de
		// sens (l'une d'elles pouvait cacher l'événement lui-même).
		if s.repetition == "" && e.Repetition != "" {
			if err := q.EffacerExceptions(ctx, e.ID); err != nil {
				return err
			}
			if err := q.EffacerConducteursFois(ctx, e.ID); err != nil {
				return err
			}
		}
		// Rappel juste avant changé : celui déjà parti (« la veille ») ne doit
		// pas empêcher le nouveau (« 15 min avant »).
		if s.rappelAvant != e.RappelAvant {
			if err := q.OublierRappelsEvenement(ctx, donnees.OublierRappelsEvenementParams{EvenementID: e.ID, Debut: time.Now().Unix()}); err != nil {
				return err
			}
		}
		if !s.carnet { // carnet désactivé : les contacts cités restent tels quels
			return nil
		}
		return enregistrerContacts(ctx, q, e.ID, s.contacts)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Événement enregistré ✓")
	retour := repetition.CleJour(s.debut)
	if j, err := time.ParseInLocation("2006-01-02", r.PostFormValue("retour"), c.Lieu); err == nil && s.repetition != "" {
		retour = repetition.CleJour(j) // ouvert depuis une de ses dates : on y revient
	}
	m.a.Rediriger(w, r, "/agenda?date="+retour)
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, err := m.evenement(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Événement introuvable.")
		return
	}
	if e.AbonnementID.Valid {
		m.a.Echec(w, r, http.StatusForbidden, "Cet événement vient d'un agenda externe : retirez l'agenda dans « Agendas externes ».")
		return
	}
	ctx := r.Context()
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		return m.a.Jeter(ctx, q, c, appli.Jete{Genre: mod, ID: e.ID, Titre: e.Titre})
	}); err != nil {
		m.a.EchecJeter(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "« "+e.Titre+" » mis à la corbeille (30 jours)")
	m.a.Rediriger(w, r, "/agenda")
}

// duJourMeme : les occurrences d'aujourd'hui pour l'accueil et le tableau de
// cuisine (calculées une fois par requête).
func (m *Module) duJourMeme(ctx context.Context, c *appli.Contexte) ([]Occurrence, error) {
	return m.aujourdhui.Lire(c, func() ([]Occurrence, error) {
		j := minuit(c.Maintenant())
		occ, err := m.Occurrences(ctx, c, j, j.AddDate(0, 0, 1))
		return sansPartis(duJour(occ, j)), err
	})
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	occ, err := m.duJourMeme(ctx, c)
	if err != nil || len(occ) == 0 {
		return appli.Resume{Info: "Rien aujourd'hui"}
	}
	return appli.Resume{Info: appli.Pluriel(len(occ), "événement aujourd'hui", "événements aujourd'hui"), Badge: len(occ)}
}

func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	occ, err := m.duJourMeme(ctx, c)
	if err != nil || len(occ) == 0 {
		return "", err
	}
	return m.a.RendreBloc("agenda/agenda", "accueil-agenda", c, occ)
}

// semaine : la phrase du résumé de la semaine (« 4 événements dont 2 où tu
// emmènes ») ; rien s'il n'y a aucun événement.
func (m *Module) semaine(ctx context.Context, c *appli.Contexte, debut, fin time.Time) (string, error) {
	occ, err := m.Occurrences(ctx, c, debut, fin)
	if occ = sansPartis(occ); err != nil || len(occ) == 0 {
		return "", err
	}
	s := appli.Pluriel(len(occ), "événement", "événements")
	moi := 0
	for _, o := range occ {
		if o.Conducteur != nil && o.Conducteur.ID == c.Membre.ID {
			moi++
		}
	}
	if moi > 0 {
		s += " dont " + strconv.Itoa(moi) + " où tu emmènes"
	}
	return s, nil
}

// blocTableau : les événements du jour, sur le tableau de cuisine (même
// vide : « Rien de prévu »).
func (m *Module) blocTableau(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	occ, err := m.duJourMeme(ctx, c)
	if err != nil {
		return "", err
	}
	return m.a.RendreBloc("agenda/agenda", "tableau-agenda", c, occ)
}

// dureeMax : la durée la plus longue d'un événement selon sa répétition.
func dureeMax(t string) time.Duration {
	jour := 24 * time.Hour
	switch t {
	case "jour", "jours":
		return jour
	case "semaine":
		return 7 * jour
	case "2semaines":
		return 14 * jour
	case "mois", "mois-rang":
		return 28 * jour
	case "2mois":
		return 59 * jour
	case "trimestre":
		return 89 * jour
	case "semestre":
		return 181 * jour
	}
	return 365 * jour
}

// heureLongue : « 10 h 30 ».
func heureLongue(t time.Time) string { return strings.Replace(t.Format("15:04"), ":", " h ", 1) }

// echeances : les événements « à rappeler » (case cochée), pour le bloc
// « À venir » de l'accueil et la notification du matin. Seul le premier
// jour d'un événement de plusieurs jours est rappelé.
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	out, err := m.changements(ctx, f, debut, fin)
	if err != nil {
		return nil, err
	}
	evts, err := m.a.Q.EvenementsPeriode(ctx, donnees.EvenementsPeriodeParams{FamilleID: f.ID, FinPeriode: fin.Unix(),
		DebutPeriode: debut.Unix(), JourMin: repetition.CleJour(debut.AddDate(-1, 0, -1))})
	if err != nil {
		return nil, err
	}
	partis, err := m.desPartis(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	aRappeler := func(e donnees.Evenement) bool { return e.Rappel == 1 && !partis[e.ID] }
	var garder []donnees.Evenement
	for _, e := range evts {
		if aRappeler(e) {
			garder = append(garder, e)
		}
	}
	lf, err := m.lesFois(ctx, f.ID, debut.Location(), debut, fin, garder, aRappeler)
	if err != nil {
		return nil, err
	}
	for _, x := range lf {
		if x.debut.Before(debut) {
			continue
		}
		o := Occurrence{Evt: x.evt, Debut: x.debut, Fin: x.fin, Jour: x.jour}
		titre := x.evt.Titre
		if x.evt.Journee == 0 {
			titre += " à " + heureLongue(x.debut)
		}
		out = append(out, appli.Echeance{Jour: minuit(x.debut), Titre: titre, Emoji: "🗓️", URL: o.Lien(), Module: mod})
	}
	return out, nil
}
