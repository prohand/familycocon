// SPDX-License-Identifier: GPL-3.0-or-later

package cadeaux

import (
	"context"
	"math"
	"strconv"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// « Anniversaire de Léa dans 3 semaines : 2 idées notées » : à toute la
// famille sauf à la personne fêtée, 3 semaines puis 1 semaine avant.

const (
	heureAnniv    = 10 // entre 10 h et 20 h, heure de la famille
	finAnniv      = 20
	rattrapeAnniv = 2 // jours de rattrapage si le serveur était arrêté
	moduleRappels = "rappels"
)

// etapeAnniv : 21 ou 7 si un rappel est dû à ce nombre de jours, sinon 0.
func etapeAnniv(jours int) int {
	for _, e := range []int{7, 21} {
		if jours <= e && jours >= e-rattrapeAnniv {
			return e
		}
	}
	return 0
}

func texteAnniv(nom string, jours, idees, reserves int) string {
	quand := "dans " + strconv.Itoa(jours) + " jours"
	switch jours {
	case 21:
		quand = "dans 3 semaines"
	case 7:
		quand = "dans une semaine"
	}
	t := "🎁 Anniversaire de " + nom + " " + quand + " : "
	if idees == 0 {
		return t + "aucune idée notée"
	}
	t += appli.Pluriel(idees, "idée notée", "idées notées")
	if reserves > 0 {
		t += ", " + appli.Pluriel(reserves, "déjà réservée", "déjà réservées")
	}
	return t
}

func (m *Module) rappelerAnniversaires(ctx context.Context, maintenant time.Time) {
	if maintenant.Minute()%10 != 0 { // toutes les 10 minutes suffisent
		return
	}
	l, err := m.a.Q.AnniversairesCadeaux(ctx)
	if err != nil {
		m.a.Journal.Error("cadeaux : anniversaires", "erreur", err)
		return
	}
	for _, x := range l {
		lieu, err := time.LoadLocation(x.Fuseau)
		if err != nil {
			lieu = time.UTC
		}
		ici := maintenant.In(lieu)
		n, ok := contacts.LireNaissance(x.Naissance)
		if !ok || ici.Hour() < heureAnniv || ici.Hour() >= finAnniv {
			continue
		}
		auj := time.Date(ici.Year(), ici.Month(), ici.Day(), 0, 0, 0, 0, lieu)
		jour := n.Prochain(auj)
		jours := int(math.Round(jour.Sub(auj).Hours() / 24)) // arrondi : changement d'heure
		etape := etapeAnniv(jours)
		if etape == 0 {
			continue
		}
		// Noté d'abord : jamais deux fois.
		cle, fait := "anniv:"+strconv.FormatInt(x.ID, 10), repetition.CleJour(jour)+"/"+strconv.Itoa(etape)
		if deja, err := m.a.Q.LireServeur(ctx, cle); err == nil && string(deja) == fait {
			continue
		}
		if err := m.a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cle, Valeur: []byte(fait)}); err != nil {
			m.a.Journal.Error("cadeaux : anniversaires", "erreur", err)
			continue
		}
		m.a.RappelerSauf(ctx, x.FamilleID, moduleRappels, mod, texteAnniv(x.Nom, jours, int(x.Idees), int(x.Reserves)), adresse(x.ID), []int64{x.ID}, appli.FinDeJour(ici))
	}
}
