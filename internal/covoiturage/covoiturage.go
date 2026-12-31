// SPDX-License-Identifier: GPL-3.0-or-later

// Package covoiturage : emmener les enfants à l'école ou au judo avec
// d'autres familles, chacun son tour (tour.go). Un rappel part la veille
// quand c'est à nous. Les autres familles peuvent lire le tableau par un
// lien, sans compte (lien.go).
//
// Droits : toute la famille voit ; les parents règlent et changent un trajet.
package covoiturage

import (
	"context"
	"database/sql"
	"html/template"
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

// Module : le module « Covoiturage ».
type Module struct{ a *appli.App }

const mod = "covoiturage"

const (
	planMax     = 20 // par famille de l'appli
	famillesMax = 6  // par covoiturage, nous compris
	nomMax      = 60
	telMax      = 30
	noteMax     = 300
	joursVus    = 56 // trajets montrés sur la fiche
	joursApercu = 14 // et dans la liste
	// heureRappel : la veille, à partir de 19 h, trois heures au plus.
	heureRappel, rappelDuree = 19, 3
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /covoiturage", mod, appli.Membre, m.liste)
	a.Route("GET /covoiturage/nouveau", mod, appli.Parent, m.formulaire)
	a.Route("POST /covoiturage", mod, appli.Parent, m.enregistrer)
	a.Route("GET /covoiturage/{id}", mod, appli.Membre, m.fiche)
	a.Route("GET /covoiturage/{id}/modifier", mod, appli.Parent, m.formulaire)
	a.Route("POST /covoiturage/{id}", mod, appli.Parent, m.enregistrer)
	a.Route("POST /covoiturage/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("GET /covoiturage/{id}/fois", mod, appli.Parent, m.formFois)
	a.Route("POST /covoiturage/{id}/fois", mod, appli.Parent, m.changerFois)
	a.Route("POST /covoiturage/{id}/recaler", mod, appli.Parent, m.recaler)
	a.Route("POST /covoiturage/{id}/lien", mod, appli.Parent, m.lien)
	// Sans session : le lien secret suffit.
	a.Mux.HandleFunc("GET /trajets/{jeton}", m.pageLien)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 2, Rendre: m.blocAccueil})
	a.AjouterCalendrier(mod, m.calendrier)
	a.AjouterDemain(mod, 3, m.demain)
	a.AjouterMinute(m.rappeler)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🚙", Texte: "Un covoiturage", URL: "/covoiturage/nouveau", Parents: true})
}

func adresse(id int64) string { return "/covoiturage/" + strconv.FormatInt(id, 10) }

// horaires : « Lundi, jeudi · aller 8 h 15, retour 16 h 30 ».
func (p *plan) horaires() string {
	var j []string
	for i, n := range []string{"lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"} {
		if strings.Contains(p.Jours, " "+strconv.Itoa(i+1)+" ") {
			j = append(j, n)
		}
	}
	s := strings.Join(j, ", ")
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	var h []string
	if p.Aller != "" {
		h = append(h, "aller "+appli.Heure(p.Aller))
	}
	if p.Retour != "" {
		h = append(h, "retour "+appli.Heure(p.Retour))
	}
	return s + " · " + strings.Join(h, ", ")
}

type ligne struct {
	donnees.Covoiturage
	Horaires string
	Jours    []jourTrajets // les deux prochains
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx, auj := r.Context(), minuit(c.Maintenant())
	l, err := m.plans(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	fin := auj.AddDate(0, 0, joursApercu)
	conges, err := m.conges(ctx, c, l, fin)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v []ligne
	for _, p := range l {
		j := parJours(p.trajets(auj, fin, conges), c)
		v = append(v, ligne{Covoiturage: p.Covoiturage, Horaires: p.horaires(), Jours: j[:min(2, len(j))]})
	}
	m.a.Afficher(w, r, c, "covoiturage/liste", "Covoiturage", mod, v)
}

// un : le covoiturage {id}, avec ses familles.
func (m *Module) un(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (plan, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := m.plans(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return plan{}, false
	}
	i := slices.IndexFunc(l, func(p plan) bool { return p.ID == id })
	if i < 0 {
		m.a.Echec(w, r, http.StatusNotFound, "Ce covoiturage n'existe plus.")
		return plan{}, false
	}
	return l[i], true
}

// part : une famille, et combien de trajets elle a faits.
type part struct {
	donnees.CovoiturageFamille
	Appel string
	Faits int
}

type vueFiche struct {
	P                      donnees.Covoiturage
	Horaires, Tour, Depuis string
	Jours                  []jourTrajets
	Parts                  []part
	Comptes                bool // des trajets sont déjà faits
	Lien, LienFin          string
	Changer                int64 // numéro du covoiturage : on peut changer un trajet (parents) ; sinon 0
	ParSemaine             bool
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	auj := minuit(c.Maintenant())
	fin := auj.AddDate(0, 0, joursVus)
	conges, err := m.conges(r.Context(), c, []plan{p}, fin)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	debut := jourDe(p.Depuis, c.Lieu)
	v := vueFiche{P: p.Covoiturage, Horaires: p.horaires(), Jours: parJours(p.trajets(auj, fin, conges), c), ParSemaine: p.Rotation == parSemaine,
		Depuis: appli.DateCourte(debut, auj)}
	v.Tour = "Un jour chacun"
	if v.ParSemaine {
		v.Tour = "Une semaine chacun"
	}
	if p.Alterne == 1 && p.Aller != "" && p.Retour != "" {
		v.Tour += ", le retour par la famille suivante"
	}
	faits := map[int64]int{}
	for _, t := range p.trajets(debut, auj, conges) {
		faits[t.Qui]++
		v.Comptes = v.Comptes || t.Qui != 0
	}
	for _, f := range p.Familles {
		v.Parts = append(v.Parts, part{CovoiturageFamille: f, Appel: lienTel(f.Tel), Faits: faits[f.ID]})
	}
	if c.EstParent() {
		v.Changer = p.ID
	}
	if c.EstParent() && p.Jeton != "" && p.JetonFin >= auj.Format(formatJour) {
		v.Lien = m.urlLien(p.Jeton)
		v.LienFin = appli.DateCourte(jourDe(p.JetonFin, c.Lieu), auj)
	}
	m.a.Afficher(w, r, c, "covoiturage/fiche", p.Nom, mod, v)
}

type caseJour struct {
	N     int
	Nom   string
	Coche bool
}

type formPlan struct {
	Nouveau                 bool
	P                       donnees.Covoiturage
	Jours                   []caseJour
	Familles                []donnees.CovoiturageFamille // lignes vides comprises
	NomMax, TelMax, NoteMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formPlan{Nouveau: r.PathValue("id") == "", NomMax: nomMax, TelMax: telMax, NoteMax: noteMax}
	titre := "Un covoiturage"
	if f.Nouveau {
		f.P = donnees.Covoiturage{Rotation: parSemaine, Rappel: 1, Depuis: c.Maintenant().Format(formatJour), Jours: " "}
		f.Familles = []donnees.CovoiturageFamille{{Nom: c.Famille.Nom, Nous: 1}}
	} else {
		p, ok := m.un(w, r, c)
		if !ok {
			return
		}
		f.P, f.Familles, titre = p.Covoiturage, p.Familles, p.Nom
	}
	for len(f.Familles) < famillesMax {
		f.Familles = append(f.Familles, donnees.CovoiturageFamille{})
	}
	for i, n := range []string{"Lun", "Mar", "Mer", "Jeu", "Ven", "Sam", "Dim"} {
		f.Jours = append(f.Jours, caseJour{i + 1, n, strings.Contains(f.P.Jours, " "+strconv.Itoa(i+1)+" ")})
	}
	m.a.Afficher(w, r, c, "covoiturage/formulaire", titre, mod, f)
}

func propre(s string) string { return strings.Join(strings.Fields(s), " ") }

func trop(s string, max int) bool { return utf8.RuneCountInString(s) > max }

func vaut1(r *http.Request, champ string) int64 {
	if r.PostFormValue(champ) == "1" {
		return 1
	}
	return 0
}

// lire : les champs du formulaire ; msg : ce qui ne va pas. ancien : le
// premier jour déjà noté, toujours accepté (un vieux covoiturage se modifie).
func lire(r *http.Request, c *appli.Contexte, ancien string) (x donnees.Covoiturage, familles []donnees.CovoiturageFamille, msg string) {
	x.Nom, x.Note = propre(r.PostFormValue("nom")), strings.TrimSpace(r.PostFormValue("note"))
	x.Aller, x.Retour, x.Rotation, x.Depuis = r.PostFormValue("aller"), r.PostFormValue("retour"), r.PostFormValue("rotation"), r.PostFormValue("depuis")
	x.Alterne, x.Vacances, x.Rappel = vaut1(r, "alterne"), vaut1(r, "vacances"), vaut1(r, "rappel")
	if x.Nom == "" || trop(x.Nom, nomMax) || trop(x.Note, noteMax) {
		return x, nil, "Donnez un nom au covoiturage (60 caractères au plus)."
	}
	x.Jours = " "
	for i := 1; i <= 7; i++ {
		if vaut1(r, "jour"+strconv.Itoa(i)) == 1 {
			x.Jours += strconv.Itoa(i) + " "
		}
	}
	if x.Jours == " " {
		return x, nil, "Cochez au moins un jour."
	}
	for _, h := range []string{x.Aller, x.Retour} {
		if _, err := time.Parse("15:04", h); h != "" && err != nil {
			return x, nil, "Heure invalide."
		}
	}
	if x.Aller == "" && x.Retour == "" {
		return x, nil, "Donnez l'heure de l'aller, du retour, ou des deux."
	}
	if x.Rotation != parSemaine && x.Rotation != parJour {
		return x, nil, "Choisissez : une semaine ou un jour chacun."
	}
	auj := c.Maintenant()
	if d, err := time.ParseInLocation(formatJour, x.Depuis, c.Lieu); err != nil || x.Depuis != ancien && (d.Before(auj.AddDate(-2, 0, 0)) || d.After(auj.AddDate(1, 0, 0))) {
		return x, nil, "Donnez le premier jour (moins de deux ans en arrière)."
	}
	nous := 0
	for i := range famillesMax {
		n := "f" + strconv.Itoa(i) + "_"
		f := donnees.CovoiturageFamille{Nom: propre(r.PostFormValue(n + "nom")), Tel: propre(r.PostFormValue(n + "tel")), Nous: vaut1(r, n+"nous"), Rang: int64(i)}
		f.ID, _ = strconv.ParseInt(r.PostFormValue(n+"id"), 10, 64)
		if f.Nom == "" && f.Nous == 0 {
			continue
		}
		if f.Nom == "" || trop(f.Nom, nomMax) || trop(f.Tel, telMax) {
			return x, nil, "Nom de famille manquant ou trop long."
		}
		nous += int(f.Nous)
		familles = append(familles, f)
	}
	if nous != 1 || len(familles) < 2 {
		return x, nil, "Il faut au moins une autre famille."
	}
	return x, familles, ""
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	var ancien plan
	if r.PathValue("id") != "" {
		var ok bool
		if ancien, ok = m.un(w, r, c); !ok {
			return
		}
	}
	x, familles, msg := lire(r, c, ancien.Depuis)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	reparti := ""
	if x.ID = ancien.ID; x.ID != 0 {
		// « Recaler le tour » pendant que la page était ouverte : le premier jour
		// et l'ordre des familles restent les nouveaux.
		if appli.PasTouche(r, "depuis") {
			x.Depuis = ancien.Depuis
		}
		ancien.ranger(familles)
		auj := minuit(c.Maintenant())
		conges, err := m.conges(ctx, c, []plan{ancien}, auj.AddDate(0, 0, joursVus))
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		// Un jour chacun, trajets du jour faits, et plus de trajet ce jour-là ou
		// la famille qui les a faits s'en va : le tour repart de demain (comme
		// « recaler »).
		faits := ancien.trajets(auj, auj.AddDate(0, 0, 1), conges)
		partie := len(faits) > 0 && faits[0].Qui != 0 &&
			!slices.ContainsFunc(familles, func(f donnees.CovoiturageFamille) bool { return f.ID == faits[0].Qui })
		if x.Rotation == parJour && ancien.aLieu(auj, conges) && (partie || !(&plan{Covoiturage: x}).aLieu(auj, conges)) &&
			max(ancien.Aller, ancien.Retour) < c.Maintenant().Format("15:04") {
			auj = auj.AddDate(0, 0, 1)
		}
		if depuis, ordre, ok := ancien.repartir(x, familles, auj, conges); ok {
			x.Depuis, familles = depuis, ordre
			for i := range familles {
				familles[i].Rang = int64(i)
			}
			reparti = " Le tour repart d'ici, avec " + familles[0].Nom + "."
		}
	} else if n, err := m.a.Q.CompterCovoiturages(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= planMax {
		m.a.Echec(w, r, http.StatusBadRequest, "20 covoiturages au plus.")
		return
	}
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		var err error
		if x.ID != 0 {
			err = q.ModifierCovoiturage(ctx, donnees.ModifierCovoiturageParams{Nom: x.Nom, Jours: x.Jours, Aller: x.Aller, Retour: x.Retour, Rotation: x.Rotation,
				Alterne: x.Alterne, Vacances: x.Vacances, Depuis: x.Depuis, Rappel: x.Rappel, Note: x.Note, ID: x.ID, FamilleID: c.Famille.ID})
		} else {
			x.ID, err = q.CreerCovoiturage(ctx, donnees.CreerCovoiturageParams{FamilleID: c.Famille.ID, Nom: x.Nom, Jours: x.Jours, Aller: x.Aller, Retour: x.Retour,
				Rotation: x.Rotation, Alterne: x.Alterne, Vacances: x.Vacances, Depuis: x.Depuis, Rappel: x.Rappel, Note: x.Note, CreeLe: time.Now().Unix()})
		}
		if err != nil {
			return err
		}
		return ecrireFamilles(ctx, q, x.ID, ancien, familles)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" : enregistré ✓"+reparti)
	m.a.Rediriger(w, r, adresse(x.ID))
}

// ecrireFamilles : celles du formulaire ; une ligne vidée est enlevée du
// tour. « Nous » reste toujours la même ligne.
func ecrireFamilles(ctx context.Context, q *donnees.Queries, id int64, ancien plan, familles []donnees.CovoiturageFamille) error {
	gardees := map[int64]bool{}
	for _, f := range familles {
		var err error
		if a, ok := ancien.famille(f.ID); ok && a.Nous == f.Nous && !gardees[f.ID] {
			gardees[f.ID] = true
			err = q.ModifierFamilleCovoiturage(ctx, donnees.ModifierFamilleCovoiturageParams{Nom: f.Nom, Tel: f.Tel, Rang: f.Rang, ID: f.ID, CovoiturageID: id})
		} else if f.Nous == 0 || ancien.ID == 0 {
			err = q.CreerFamilleCovoiturage(ctx, donnees.CreerFamilleCovoiturageParams{CovoiturageID: id, Nom: f.Nom, Tel: f.Tel, Nous: f.Nous, Rang: f.Rang})
		}
		if err != nil {
			return err
		}
	}
	for _, a := range ancien.Familles {
		if !gardees[a.ID] {
			if err := q.SupprimerFamilleCovoiturage(ctx, donnees.SupprimerFamilleCovoiturageParams{ID: a.ID, CovoiturageID: id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerCovoiturage(r.Context(), donnees.SupprimerCovoiturageParams{ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, p.Nom+" supprimé")
	m.a.Rediriger(w, r, "/covoiturage")
}

// unTrajet : le trajet (jour, sens) demandé, s'il existe et n'est pas passé.
func (m *Module) unTrajet(w http.ResponseWriter, r *http.Request, c *appli.Contexte, p plan) (trajet, bool) {
	auj := minuit(c.Maintenant())
	jour, sens := r.FormValue("jour"), r.FormValue("sens")
	if d, err := time.ParseInLocation(formatJour, jour, c.Lieu); err == nil && !d.Before(auj) && d.Before(auj.AddDate(0, 0, joursVus)) {
		conges, err := m.conges(r.Context(), c, []plan{p}, d.AddDate(0, 0, 1))
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return trajet{}, false
		}
		for _, t := range p.trajets(d, d.AddDate(0, 0, 1), conges) {
			if t.Sens == sens {
				return t, true
			}
		}
	}
	m.a.Echec(w, r, http.StatusBadRequest, "Pas de trajet ce jour-là : rechargez la page.")
	return trajet{}, false
}

// formFois : changer un seul trajet.
func (m *Module) formFois(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	t, ok := m.unTrajet(w, r, c, p)
	if !ok {
		return
	}
	m.a.Afficher(w, r, c, "covoiturage/fois", p.Nom, mod, struct {
		P        donnees.Covoiturage
		T        trajet
		Quand    string
		Familles []donnees.CovoiturageFamille
	}{p.Covoiturage, t, appli.Minuscule(appli.Quand(jourDe(t.Jour, c.Lieu), c.Maintenant())), p.Familles})
}

// changerFois : qui = une famille, « personne » (pas de trajet) ou « tour »
// (comme prévu).
func (m *Module) changerFois(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	t, ok := m.unTrajet(w, r, c, p)
	if !ok {
		return
	}
	var err error
	switch v := r.PostFormValue("qui"); v {
	case "tour":
		err = m.a.Q.OublierFoisCovoiturage(ctx, donnees.OublierFoisCovoiturageParams{CovoiturageID: p.ID, Jour: t.Jour, Sens: t.Sens})
	default:
		id, _ := strconv.ParseInt(v, 10, 64)
		if _, connue := p.famille(id); !connue && v != "personne" {
			m.a.Echec(w, r, http.StatusBadRequest, "Choisissez une famille.")
			return
		}
		if id == t.Qui && !t.Change {
			break // rien de changé : ce trajet suit toujours le tour
		}
		err = m.a.Q.ChangerFoisCovoiturage(ctx, donnees.ChangerFoisCovoiturageParams{CovoiturageID: p.ID, Jour: t.Jour, Sens: t.Sens,
			Qui: sql.NullInt64{Int64: id, Valid: id > 0}})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Celui de demain passe à nous après l'heure du rappel : il repart ce soir.
	demain := minuit(c.Maintenant()).AddDate(0, 0, 1)
	if t.Jour == demain.Format(formatJour) && p.Rappele == t.Jour && !t.Nous {
		if p, ok = m.un(w, r, c); !ok { // relu, avec l'échange
			return
		}
		if t, ok = m.unTrajet(w, r, c, p); !ok {
			return
		}
		if t.Nous {
			if err := m.a.Q.CovoiturageRappele(ctx, donnees.CovoiturageRappeleParams{ID: p.ID}); err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
		}
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Trajet changé ✓ La suite ne bouge pas.")
	m.a.Rediriger(w, r, adresse(p.ID))
}

// recaler : le tour repart d'aujourd'hui (ou du lundi) avec cette famille ;
// un jour chacun et les trajets du jour déjà faits : il repart de demain ;
// pas encore commencé, il garde son premier jour.
func (m *Module) recaler(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.un(w, r, c)
	if !ok {
		return
	}
	qui, _ := strconv.ParseInt(r.PostFormValue("qui"), 10, 64)
	i := slices.IndexFunc(p.Familles, func(f donnees.CovoiturageFamille) bool { return f.ID == qui })
	if i < 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez une famille.")
		return
	}
	depuis := c.Maintenant()
	if p.Rotation == parSemaine {
		depuis = repetition.Lundi(depuis)
	} else if max(p.Aller, p.Retour) < depuis.Format("15:04") {
		depuis = depuis.AddDate(0, 0, 1)
	}
	x, n := p.Covoiturage, len(p.Familles)
	x.Depuis = max(x.Depuis, depuis.Format(formatJour))
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		for k := range n {
			f := p.Familles[(i+k)%n]
			if err := q.ModifierFamilleCovoiturage(ctx, donnees.ModifierFamilleCovoiturageParams{Nom: f.Nom, Tel: f.Tel, Rang: int64(k), ID: f.ID, CovoiturageID: p.ID}); err != nil {
				return err
			}
		}
		return q.ModifierCovoiturage(ctx, donnees.ModifierCovoiturageParams{Nom: x.Nom, Jours: x.Jours, Aller: x.Aller, Retour: x.Retour, Rotation: x.Rotation,
			Alterne: x.Alterne, Vacances: x.Vacances, Depuis: x.Depuis, Rappel: x.Rappel, Note: x.Note, ID: x.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Le tour repart avec "+p.Familles[i].Nom+" ✓")
	m.a.Rediriger(w, r, adresse(p.ID))
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	maintenant := c.Maintenant()
	auj := minuit(maintenant)
	n, err := m.a.Q.CompterCovoiturages(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	if n == 0 {
		return appli.Resume{Info: "Chacun son tour", Vide: true}
	}
	l, err := m.periode(ctx, c, auj, auj.AddDate(0, 0, joursApercu))
	if err != nil {
		return appli.Resume{}
	}
	prochain, jour, heure := "", auj.Format(formatJour), maintenant.Format("15:04")
	for _, x := range l {
		for _, t := range x.Trajets {
			passe := t.Jour == jour && t.Heure < heure // comme le bloc de l'accueil
			if t.Nous && !passe && (prochain == "" || t.Jour < prochain) {
				prochain = t.Jour
			}
		}
	}
	if prochain == "" {
		return appli.Resume{Info: "Pas à nous bientôt"}
	}
	return appli.Resume{Info: "À nous " + appli.Minuscule(appli.Quand(jourDe(prochain, c.Lieu), maintenant))}
}

// blocAccueil : ce qui reste aujourd'hui, et les trajets de demain dès midi.
func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	maintenant := c.Maintenant()
	auj, n := minuit(maintenant), 1
	if maintenant.Hour() >= 12 {
		n = 2
	}
	l, err := m.periode(ctx, c, auj, auj.AddDate(0, 0, n))
	if err != nil {
		return "", err
	}
	jour, heure := auj.Format(formatJour), maintenant.Format("15:04")
	type covoit struct {
		ID    int64
		Nom   string
		Jours []jourTrajets
	}
	var v []covoit
	for _, x := range l {
		reste := slices.DeleteFunc(x.Trajets, func(t trajet) bool { return t.Jour == jour && t.Heure < heure })
		if len(reste) > 0 {
			v = append(v, covoit{x.ID, x.Nom, parJours(reste, c)})
		}
	}
	if len(v) == 0 {
		return "", nil
	}
	return m.a.RendreBloc("covoiturage/liste", "accueil-covoiturage", c, v)
}

// calendrier : seulement les jours où c'est à nous.
func (m *Module) calendrier(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.ElementJour, error) {
	l, err := m.periode(ctx, c, debut, fin)
	var out []appli.ElementJour
	for _, x := range l {
		for _, t := range x.Trajets {
			if t.Nous {
				out = append(out, appli.ElementJour{Jour: t.Jour, Emoji: "🚙", Titre: x.Nom + " : " + t.Sens + " à " + t.Dite(), URL: adresse(x.ID), Module: mod, PourParents: true})
			}
		}
	}
	return out, err
}

// demain : résumé du soir, « Judo : à nous (aller à 14 h) ».
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]string, error) {
	l, err := m.periode(ctx, c, debut, fin)
	var out []string
	for _, x := range l {
		if n := aNous(x.Trajets); n != "" {
			out = append(out, x.Nom+" : à nous de conduire ("+n+")")
		}
	}
	return out, err
}

// rappeler : la veille à 19 h, quand c'est notre tour.
func (m *Module) rappeler(ctx context.Context, maintenant time.Time) {
	l, err := m.a.Q.CovoituragesARappeler(ctx)
	if err != nil {
		m.a.Journal.Error("covoiturage : rappels", "erreur", err)
		return
	}
	for len(l) > 0 {
		n := 1
		for n < len(l) && l[n].FamilleID == l[0].FamilleID {
			n++
		}
		c, textes, err := m.aRappeler(ctx, l[:n], maintenant)
		if err != nil {
			m.a.Journal.Error("covoiturage : rappels", "famille", l[0].FamilleID, "erreur", err)
		}
		for _, t := range textes {
			m.a.RappelerDepuis(ctx, c.Famille.ID, "rappels", mod, t.texte, t.url, m.a.Parents(ctx, c), appli.FinDeJour(maintenant.In(c.Lieu)))
		}
		l = l[n:]
	}
}

type rappel struct{ texte, url string }

// aRappeler : ce qu'il faut dire ce soir. Chaque covoiturage regardé est
// noté d'abord : jamais deux rappels, et rien à recalculer de la soirée.
func (m *Module) aRappeler(ctx context.Context, plans []donnees.Covoiturage, maintenant time.Time) (*appli.Contexte, []rappel, error) {
	f, err := m.a.Q.FamilleParID(ctx, plans[0].FamilleID)
	if err != nil {
		return nil, nil, err
	}
	c := m.a.NouveauContexte(donnees.Membre{FamilleID: f.ID, Role: appli.RoleParent}, f, "", nil)
	ici := maintenant.In(c.Lieu)
	if h := ici.Hour(); !c.Actif(mod) || h < heureRappel || h >= heureRappel+rappelDuree {
		return nil, nil, nil
	}
	demain := minuit(ici).AddDate(0, 0, 1)
	cle := demain.Format(formatJour)
	if !slices.ContainsFunc(plans, func(p donnees.Covoiturage) bool { return p.Rappele != cle }) {
		return nil, nil, nil
	}
	l, err := m.periode(ctx, c, demain, demain.AddDate(0, 0, 1))
	if err != nil {
		return nil, nil, err
	}
	for _, p := range plans {
		if err := m.a.Q.CovoiturageRappele(ctx, donnees.CovoiturageRappeleParams{Rappele: cle, ID: p.ID}); err != nil {
			return nil, nil, err
		}
	}
	var out []rappel
	for _, x := range l {
		n := aNous(x.Trajets)
		if n == "" || x.Rappel == 0 || x.Rappele == cle {
			continue
		}
		out = append(out, rappel{"Demain, " + x.Nom + " : à nous de conduire (" + n + ")", adresse(x.ID)})
	}
	return c, out, nil
}
