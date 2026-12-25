// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Changement de fuseau de la famille :
//   - une journée entière garde sa date (de minuit à minuit dans le nouveau
//     fuseau) ;
//   - un événement à une heure précise garde son instant. Il peut alors
//     changer de jour (20 h en Martinique, c'est 1 h le lendemain à Paris) :
//     s'il revient, ses jours de la semaine, sa date de fin et ses fois
//     annulées, modifiées ou avec un autre conducteur suivent.

// changerFuseau : tous les événements de la famille.
func changerFuseau(ctx context.Context, q *donnees.Queries, famille int64, avant, apres *time.Location) error {
	l, err := q.EvenementsARecaler(ctx, famille)
	if err != nil {
		return err
	}
	for _, e := range l {
		if err := recaler(ctx, q, e, avant, apres); err != nil {
			return err
		}
	}
	return nil
}

// recalerUn : un événement remis de la corbeille, jeté avant le changement.
func recalerUn(ctx context.Context, q *donnees.Queries, famille, id int64, avant, apres *time.Location) error {
	e, err := q.EvenementARecaler(ctx, donnees.EvenementARecalerParams{ID: id, FamilleID: famille})
	if err != nil {
		return err
	}
	return recaler(ctx, q, e, avant, apres)
}

func recaler(ctx context.Context, q *donnees.Queries, e donnees.Evenement, avant, apres *time.Location) error {
	memeHeure := func(unix int64) int64 {
		t := time.Unix(unix, 0).In(avant)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, apres).Unix()
	}
	n := e // l'événement dans le nouveau fuseau
	if e.Journee == 1 {
		n.Debut, n.Fin = memeHeure(e.Debut), memeHeure(e.Fin)
	}
	d0, d1 := time.Unix(e.Debut, 0).In(avant), time.Unix(n.Debut, 0).In(apres)
	ecart := int(numeroJour(d1) - numeroJour(d0)) // -1, 0 ou 1 jour
	if ecart != 0 && e.Repetition != "" {
		n.Repetition = decalerJours(e.Repetition, ecart)
		n.RepetitionFin = decalerDate(e.RepetitionFin, ecart)
	}
	if n != e {
		if err := q.RecalerEvenement(ctx, donnees.RecalerEvenementParams{Debut: n.Debut, Fin: n.Fin, Repetition: n.Repetition,
			RepetitionFin: n.RepetitionFin, ID: e.ID}); err != nil {
			return err
		}
	}
	if e.Repetition == "" {
		return nil // pas de fois annulées ni modifiées
	}

	exceptions, err := q.ExceptionsEvenement(ctx, e.ID)
	if err != nil {
		return err
	}
	for _, x := range exceptions {
		if x.Modifiee == 1 && x.NouvelleJournee == 1 {
			if err := q.DeplacerFoisJournee(ctx, donnees.DeplacerFoisJourneeParams{NouveauDebut: memeHeure(x.NouveauDebut),
				NouveauFin: memeHeure(x.NouveauFin), EvenementID: e.ID, Jour: x.Jour}); err != nil {
				return err
			}
		}
	}
	if ecart == 0 {
		return nil // les fois gardent leur date
	}
	regle := lireRegle(e.Repetition)
	for _, x := range exceptions {
		if jour := jourDeplace(regle, d0, d1, x.Jour, ecart); jour != "" {
			err = q.DeplacerException(ctx, donnees.DeplacerExceptionParams{Nouveau: jour, EvenementID: e.ID, Jour: x.Jour})
		} else {
			err = q.RetirerException(ctx, donnees.RetirerExceptionParams{EvenementID: e.ID, Jour: x.Jour})
		}
		if err != nil {
			return err
		}
	}
	if err := q.PoserExceptions(ctx, e.ID); err != nil {
		return err
	}
	conducteurs, err := q.ConducteursEvenement(ctx, e.ID)
	if err != nil {
		return err
	}
	for _, x := range conducteurs {
		if jour := jourDeplace(regle, d0, d1, x.Jour, ecart); jour != "" {
			err = q.DeplacerConducteurFois(ctx, donnees.DeplacerConducteurFoisParams{Nouveau: jour, EvenementID: e.ID, Jour: x.Jour})
		} else {
			err = q.RetirerConducteurFois(ctx, donnees.RetirerConducteurFoisParams{EvenementID: e.ID, Jour: x.Jour})
		}
		if err != nil {
			return err
		}
	}
	return q.PoserConducteursFois(ctx, e.ID)
}

// jourDeplace : la date, dans le nouveau fuseau, de la fois qui avait lieu
// le jour cle. d0 et d1 : la première fois, dans l'ancien et le nouveau.
// Chaque semaine ou certains jours : le même écart partout. Par mois : la
// fois du même rang (le 1er du mois devient le 28, le 30 ou le 31, pas
// toujours « la veille »). Vide : l'événement n'avait pas lieu ce jour-là
// (il a été modifié depuis), la ligne ne sert plus.
func jourDeplace(r regle, d0, d1 time.Time, cle string, ecart int) string {
	switch r.Type {
	case "mois", "2mois", "trimestre", "semestre", "mois-rang", "an":
	default:
		return decalerDate(cle, ecart)
	}
	j, err := time.Parse("2006-01-02", cle)
	if err != nil {
		return ""
	}
	k := (j.Year()-d0.Year())*12 + int(j.Month()) - int(d0.Month())
	decale := moisDecale
	if r.Type == "mois-rang" {
		decale = rangDecale
	}
	if k < 0 || k%moisEntre(r.Type) != 0 || repetition.CleJour(decale(d0, k, d0.Location())) != cle {
		return ""
	}
	return repetition.CleJour(decale(d1, k, d1.Location()))
}

// decalerDate : « 2026-12-28 » n jours plus tard (vide ou abîmée : telle quelle).
func decalerDate(cle string, n int) string {
	j, err := time.Parse("2006-01-02", cle)
	if err != nil {
		return cle
	}
	return repetition.CleJour(j.AddDate(0, 0, n))
}

// decalerJours : « certains jours » (mardi et jeudi → mercredi et vendredi).
// Les autres répétitions suivent la date de début.
func decalerJours(s string, n int) string {
	r := lireRegle(s)
	if r.Type != repetition.Jours {
		return s
	}
	var jours [8]bool
	for i := 1; i <= 7; i++ {
		jours[(i-1+n+7)%7+1] = r.Jours[i]
	}
	r.Jours = jours
	return r.String()
}
