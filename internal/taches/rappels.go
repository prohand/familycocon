// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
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

// rappelDu : faut-il rappeler la tâche à cet instant (heure de la famille) ?
// Renvoie la fois en cours (pour savoir si elle est faite, et à qui elle est).
func rappelDu(t donnees.Tache, maintenant time.Time, d derniere) (passage, bool) {
	regle := repetition.Lire(t.Repetition)
	p := passageDuJour(t, regle, maintenant, d)
	auj := repetition.CleJour(maintenant)
	heure := t.Rappel
	if p.Reporte && t.ReporteHeure != "" && p.Jour == auj {
		heure = t.ReporteHeure // « Ce soir »
	}
	h, err := time.Parse(formatHeure, heure)
	if err != nil {
		return p, false
	}
	cible := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), h.Hour(), h.Minute(), 0, 0, maintenant.Location())
	// Pas avant l'heure, pas trop tard, pas pour une tâche créée après.
	if maintenant.Before(cible) || maintenant.Sub(cible) > fenetreRappel || t.CreeLe > cible.Unix() {
		return p, false
	}
	if !p.AFaire || p.AVenir {
		return p, false
	}
	switch {
	case p.Jour != "":
		// Un jour précis (une fois, règle datée, report) : ce jour-là.
		return p, p.Jour == auj
	case regle.Type == repetition.Semaine || regle.Type == repetition.DeuxSemaines || regle.Type == repetition.Mois:
		// Le premier jour de la période.
		hier, _ := regle.Occurrence(maintenant.AddDate(0, 0, -1))
		return p, hier != p.Cle
	}
	return p, true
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
			Rappel: t.Rappel, DateRappel: t.DateRappel, ReporteCle: t.ReporteCle, ReporteAu: t.ReporteAu, ReporteHeure: t.ReporteHeure,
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
		p, du := rappelDu(tache, ici, dern)
		if !du {
			continue
		}
		// Déjà faite ?
		if _, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
			continue
		}
		// Une seule fois par jour (marqué d'abord : jamais deux fois).
		if n, err := m.a.Q.MarquerRappelTache(ctx, donnees.MarquerRappelTacheParams{TacheID: t.ID, Jour: repetition.CleJour(ici), EnvoyeLe: maintenant.Unix()}); err != nil || n == 0 {
			if err != nil {
				m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
			}
			continue
		}
		membres, err := m.a.Q.MembresDeFamille(ctx, t.FamilleID)
		if err != nil {
			m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
			continue
		}
		var pour []int64 // vide : toute la famille
		// Tour de rôle : avec les tours passés (« ⏭️ Passer au suivant »).
		var dec decalages
		if t.Tour != "" {
			passes, err := m.a.Q.ToursPassesTache(ctx, t.ID)
			if err != nil {
				m.a.Journal.Error("rappel d'une tâche", "tache", t.ID, "erreur", err)
				continue
			}
			dec = decalages{t.ID: passes}
		}
		qui := assigneNumero(tache, p.Numero, appli.MembresParID(membres), dec)
		switch {
		case t.Privee == 1:
			// Privée : son créateur seul.
			if !t.CreePar.Valid {
				continue
			}
			pour = []int64{t.CreePar.Int64}
		case qui != nil:
			pour = []int64{qui.ID}
		case t.PourParents == 1:
			// « Parents » : les parents.
			for _, mb := range membres {
				if mb.Role == appli.RoleParent {
					pour = append(pour, mb.ID)
				}
			}
			if len(pour) == 0 {
				continue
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
				continue // surtout pas « toute la famille » (pour vide)
			}
		}
		m.a.Rappeler(ctx, t.FamilleID, mod, "⏰ "+t.Emoji+" "+t.Titre, "/taches", pour)
		m.a.Journal.Info("rappel d'une tâche envoyé", "tache", t.ID)
	}
	// Une fois par jour : les traces de plus de 60 jours sont oubliées.
	if maintenant.Hour() == 3 && maintenant.Minute() == 0 {
		if err := m.a.Q.OublierRappelsTaches(ctx, maintenant.AddDate(0, 0, -60).Unix()); err != nil {
			m.a.Journal.Warn("rappels des tâches : nettoyage", "erreur", err)
		}
	}
}
