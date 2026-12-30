// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Rappel d'une tâche : une heure (« 18:00 », heure de la famille). Chaque
// jour où la tâche revient, si elle n'est pas encore faite, une
// notification part vers celui qui doit la faire (le membre choisi ou celui
// dont c'est le tour ; « tout le monde » : toute la famille, ou les parents
// pour une tâche cachée aux enfants ; privée : son créateur).
//
//   - chaque jour, certains jours : ces jours-là ;
//   - chaque semaine, toutes les 2 semaines, chaque mois : le premier jour
//     de la période (lundi, 1er du mois) ;
//   - le 15 du mois, tous les 10 jours, 3 mois après la dernière fois : le
//     jour prévu ;
//   - une fois : le jour choisi (date_rappel), ou sinon chaque jour jusqu'à
//     ce qu'elle soit faite ;
//   - une fois reportée : le jour du report (« Ce soir » : à 19 h).
//
// En plus, « en avance » (rappel_avant) : 15 min ou 1 h avant l'heure, ou la
// veille à 18 h.
//
// Une seule fois par tâche et par jour (table taches_rappels). Un serveur
// arrêté à l'heure du rappel l'envoie à son retour, s'il revient moins de
// fenetreRappel après.

const (
	formatHeure   = "15:04"
	formatDate    = "2006-01-02"
	fenetreRappel = 15 * time.Minute
)

// lireRappel : l'heure (vide : pas de rappel) et le jour du formulaire. Le
// jour ne sert qu'à une tâche « une fois » ; il compte aussi sans heure (la
// tâche est à faire ce jour-là, puis en retard).
func lireRappel(heure, date string, regle repetition.Regle) (string, string, string) {
	heure, date = strings.TrimSpace(heure), strings.TrimSpace(date)
	if heure != "" {
		h, err := time.Parse(formatHeure, heure)
		if err != nil || len(heure) > 5 {
			return "", "", "Heure du rappel illisible (ex. : 18:00)."
		}
		heure = h.Format(formatHeure)
	}
	if regle.Repete() || date == "" {
		return heure, "", ""
	}
	d, err := time.Parse(formatDate, date)
	if err != nil || d.Year() < 2000 || d.Year() > 2200 {
		return "", "", "Date illisible."
	}
	return heure, d.Format(formatDate), ""
}

// texteRappel : « ⏰ 18:00 », « ⏰ 28/11 à 18:00 », et l'année si ce n'est
// pas celle d'aujourd'hui (« ⏰ 14/01/2027 à 12:30 »).
func texteRappel(t donnees.Tache, maintenant time.Time) string {
	if t.Rappel == "" {
		return ""
	}
	if d, err := time.Parse(formatDate, t.DateRappel); err == nil {
		return "⏰ " + appli.DateCourte(d, maintenant) + " à " + t.Rappel
	}
	return "⏰ " + t.Rappel
}

// prevueLe : la fois p est-elle prévue précisément ce jour-là (heure de la
// famille) ? Chaque semaine, quinzaine, mois : le premier jour de la période.
func prevueLe(regle repetition.Regle, p passage, jour time.Time) bool {
	switch {
	case !p.AFaire || p.AVenir:
		return false
	case p.Jour != "":
		// Un jour précis (une fois, règle datée, report) : ce jour-là.
		return p.Jour == repetition.CleJour(jour)
	case regle.Type == repetition.Semaine || regle.Type == repetition.DeuxSemaines || regle.Type == repetition.Mois:
		hier, _ := regle.Occurrence(jour.AddDate(0, 0, -1))
		return hier != p.Cle
	}
	return true
}

// heureLe : l'heure de la tâche ce jour-là, et si elle en a une.
func heureLe(t donnees.Tache, p passage, jour time.Time) (time.Time, bool) {
	heure := t.Rappel
	if p.Reporte && t.ReporteHeure != "" && p.Jour == repetition.CleJour(jour) {
		heure = t.ReporteHeure // « Ce soir »
	}
	h, err := time.Parse(formatHeure, heure)
	return time.Date(jour.Year(), jour.Month(), jour.Day(), h.Hour(), h.Minute(), 0, 0, jour.Location()), err == nil
}

// aLHeure : l'instant prévu vient-il de passer ? Pas avant l'heure, pas trop
// tard, pas pour une tâche créée après (créée à 18:00:40 pour 18:00 : c'est
// encore la bonne minute).
func aLHeure(t donnees.Tache, prevu, maintenant time.Time) bool {
	return !maintenant.Before(prevu) && maintenant.Sub(prevu) <= fenetreRappel && t.CreeLe < prevu.Unix()+60
}

// rappelDu : faut-il rappeler la tâche à cet instant (heure de la famille) ?
// Renvoie la fois en cours (pour savoir si elle est faite, et à qui elle est).
func rappelDu(t donnees.Tache, maintenant time.Time, d derniere) (passage, bool) {
	return rappelLe(t, maintenant, maintenant, d)
}

// rappelLe : comme rappelDu, pour la fois du jour donné (hier : rappel de
// 23:55, serveur revenu après minuit).
func rappelLe(t donnees.Tache, jour, maintenant time.Time, d derniere) (passage, bool) {
	regle := repetition.Lire(t.Repetition)
	p := passageDuJour(t, regle, jour, d)
	cible, ok := heureLe(t, p, jour)
	return p, ok && aLHeure(t, cible, maintenant) && prevueLe(regle, p, jour)
}

// --- Rappel en avance (colonne rappel_avant), en plus de celui du jour ---

const (
	avant15min  = "15min"
	avant1h     = "1h"
	avantVeille = "veille" // la veille à 18 h (comme l'agenda)
	heureVeille = 18
)

// lireRappelAvant : le rappel en avance du formulaire, s'il a un sens.
func lireRappelAvant(v string, s saisieTache) (string, string) {
	switch v {
	case "":
	case avant15min, avant1h:
		if s.rappel == "" {
			return "", "Rappel en avance : indiquez aussi l'heure."
		}
	case avantVeille:
		if s.regle.Type == repetition.Unique && s.dateRappel == "" {
			return "", "Rappel la veille : choisissez le jour de la tâche."
		}
		if s.regle.Type == repetition.Jour {
			return "", "Rappel la veille : pas pour une tâche de chaque jour."
		}
	default:
		return "", "Rappel en avance invalide."
	}
	return v, ""
}

// rappelAvance : faut-il envoyer maintenant le rappel en avance d'une fois
// d'aujourd'hui ou de demain ? Renvoie cette fois, sa clé d'envoi (une par
// jour, heure et avance choisis : reportée ou réglée autrement, elle est de
// nouveau rappelée), le texte et
// le jour visé (qui est absent ce jour-là ne compte pas dans le tour).
func rappelAvance(t donnees.Tache, maintenant time.Time, d derniere) (p passage, cle, texte, leJour string, du bool) {
	if t.RappelAvant == "" {
		return p, "", "", "", false
	}
	regle := repetition.Lire(t.Repetition)
	for i := range 2 {
		jour := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day()+i, 12, 0, 0, 0, maintenant.Location())
		p = passageDuJour(t, regle, jour, d)
		if !prevueLe(regle, p, jour) || (!regle.Repete() && p.Jour == "" && t.RappelAvant == avantVeille) {
			continue
		}
		cible, aHeure := heureLe(t, p, jour)
		var prevu time.Time
		switch {
		case t.RappelAvant == avantVeille:
			prevu = time.Date(jour.Year(), jour.Month(), jour.Day()-1, heureVeille, 0, 0, 0, jour.Location())
			texte = "Demain"
			if aHeure {
				texte += " à " + cible.Format(formatHeure)
			}
		case !aHeure || !maintenant.Before(cible):
			continue // sans heure, ou déjà l'heure : le rappel du jour suffit
		case t.RappelAvant == avant15min:
			prevu, texte = cible.Add(-15*time.Minute), "À "+cible.Format(formatHeure)
		default:
			prevu, texte = cible.Add(-time.Hour), "À "+cible.Format(formatHeure)
		}
		if aLHeure(t, prevu, maintenant) {
			return p, "avant " + repetition.CleJour(jour) + " " + cible.Format(formatHeure) + " " + t.RappelAvant, texte, repetition.CleJour(jour), true
		}
	}
	return p, "", "", "", false
}

// envoyerRappels : chaque minute, les rappels arrivés à leur heure.
func (m *Module) envoyerRappels(ctx context.Context, maintenant time.Time) {
	l, err := m.a.Q.TachesAvecRappel(ctx)
	if err != nil {
		m.a.Journal.Error("rappels des tâches", "erreur", err)
		return
	}
	lieux := map[string]*time.Location{}
	for _, t := range l {
		lieu, ok := lieux[t.Fuseau]
		if !ok {
			if lieu, err = time.LoadLocation(t.Fuseau); err != nil {
				lieu = time.UTC
			}
			lieux[t.Fuseau] = lieu
		}
		ici := maintenant.In(lieu)
		tache := donnees.Tache{ID: t.ID, FamilleID: t.FamilleID, AssigneA: t.AssigneA, Tour: t.Tour, Repetition: t.Repetition,
			Rappel: t.Rappel, DateRappel: t.DateRappel, ReporteCle: t.ReporteCle, ReporteAu: t.ReporteAu, ReporteHeure: t.ReporteHeure, RappelAvant: t.RappelAvant,
			CreePar: t.CreePar, CreeLe: t.CreeLe}
		var dern derniere
		if repetition.Lire(t.Repetition).Type == repetition.Apres {
			l, err := m.dernieresFaites(ctx, t.FamilleID, t.ID, lieu)
			if err != nil {
				m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
				continue
			}
			dern = l[t.ID]
		}
		for i := range 2 { // aujourd'hui, et hier juste après minuit
			if i == 1 && ici.Hour() > 0 {
				break
			}
			jour := ici.AddDate(0, 0, -i)
			if p, du := rappelLe(tache, jour, ici, dern); du {
				m.envoyerRappel(ctx, t, tache, p, repetition.CleJour(jour), "⏰ "+t.Emoji+" "+t.Titre, repetition.CleJour(jour), ici, time.Time{})
			}
		}
		if p, cle, quand, jour, du := rappelAvance(tache, ici, dern); du {
			// « Demain » ne dit vrai que jusqu'à minuit, « À 18:00 » jusqu'à l'heure.
			jusqua := appli.FinDeJour(ici).Jusqua
			if j, err := time.ParseInLocation(formatDate, jour, lieu); err == nil && t.RappelAvant != avantVeille {
				if cible, ok := heureLe(tache, p, j); ok {
					jusqua = cible
				}
			}
			m.envoyerRappel(ctx, t, tache, p, cle, "⏰ "+quand+" : "+t.Emoji+" "+t.Titre, jour, ici, jusqua)
		}
	}
}

// menageRappels : une fois par jour, les traces de plus de 60 jours.
func (m *Module) menageRappels(ctx context.Context, maintenant time.Time) {
	if err := m.a.Q.OublierRappelsTaches(ctx, maintenant.AddDate(0, 0, -60).Unix()); err != nil {
		m.a.Journal.Warn("rappels des tâches : nettoyage", "erreur", err)
	}
}

// envoyerRappel : le rappel de la fois p, à ceux qui doivent la faire, si elle
// n'est pas faite. ici : maintenant, à l'heure de la famille. cle : ce rappel-là, envoyé une seule fois.
// jour : celui où elle est à faire (demain pour « la veille »). jusqua : après,
// le texte est faux (zéro : pas de limite).
func (m *Module) envoyerRappel(ctx context.Context, t donnees.TachesAvecRappelRow, tache donnees.Tache, p passage, cle, texte, jour string, ici, jusqua time.Time) {
	// Déjà faite ?
	if _, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
		return
	}
	// Une seule fois par jour (marqué d'abord : jamais deux fois).
	if n, err := m.a.Q.MarquerRappelTache(ctx, donnees.MarquerRappelTacheParams{TacheID: t.ID, Jour: cle, EnvoyeLe: ici.Unix()}); err != nil || n == 0 {
		if err != nil {
			m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
		}
		return
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, t.FamilleID)
	if err != nil {
		m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
		return
	}
	// Tour de rôle : avec les tours passés (« ⏭️ Passer au suivant »).
	var s tours
	if t.Tour != "" {
		if s, _, err = m.toursTache(ctx, tache, repetition.CleJour(ici)); err != nil {
			m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
			return
		}
	}
	qui := assigneNumero(tache, p.Numero, jourFait(p, jour), appli.MembresParID(membres), s)
	pour, ok := destinataires(t, qui, membres)
	if !ok {
		return
	}
	m.a.Rappeler(ctx, t.FamilleID, mod, texte, "/taches", pour, appli.Validite{Jusqua: jusqua, Texte: func(ctx context.Context) string {
		// Cochée ou supprimée avant que l'envoi réussisse : plus rien à rappeler.
		if _, err := m.a.Q.TacheParID(ctx, donnees.TacheParIDParams{ID: t.ID, FamilleID: t.FamilleID}); errors.Is(err, sql.ErrNoRows) {
			return ""
		}
		if _, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
			return ""
		}
		return texte
	}})
	m.a.Journal.Info("rappel d'une tâche : à l'heure, remis aux notifications", "tache", t.ID)
}

// destinataires : les membres à prévenir (vide : toute la famille) ; faux :
// personne. qui : celui dont c'est le tour, ou nil.
func destinataires(t donnees.TachesAvecRappelRow, qui *donnees.Membre, membres []donnees.Membre) (pour []int64, ok bool) {
	switch {
	case t.Privee == 1:
		// Privée : son créateur seul.
		if !t.CreePar.Valid {
			return nil, false
		}
		pour = []int64{t.CreePar.Int64}
	case qui != nil && !appli.ModulesCaches(*qui)[mod]:
		pour = []int64{qui.ID}
	case qui != nil || t.PourParents == 1:
		// « Parents » : les parents. Aussi pour un enfant à qui les tâches sont
		// cachées : il ne recevrait rien.
		for _, mb := range membres {
			if mb.Role == appli.RoleParent {
				pour = append(pour, mb.ID)
			}
		}
		if len(pour) == 0 {
			return nil, false
		}
	case t.Cachee == 1:
		// Pour « tout le monde » mais cachée aux enfants : les parents (et
		// son créateur).
		for _, mb := range membres {
			if mb.Role == appli.RoleParent || (t.CreePar.Valid && mb.ID == t.CreePar.Int64) {
				pour = append(pour, mb.ID)
			}
		}
		if len(pour) == 0 {
			return nil, false // surtout pas « toute la famille » (pour vide)
		}
	}
	return pour, true
}
