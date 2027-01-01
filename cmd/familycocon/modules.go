// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"familycocon/internal/abonnements"
	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/cadeaux"
	"familycocon/internal/colis"
	"familycocon/internal/compteurs"
	"familycocon/internal/contacts"
	"familycocon/internal/courses"
	"familycocon/internal/covoiturage"
	"familycocon/internal/ecole"
	"familycocon/internal/enfants"
	"familycocon/internal/fetes"
	"familycocon/internal/fidelite"
	"familycocon/internal/foyer"
	"familycocon/internal/frais"
	"familycocon/internal/habitudes"
	"familycocon/internal/inventaire"
	"familycocon/internal/medicaments"
	"familycocon/internal/menus"
	"familycocon/internal/notes"
	"familycocon/internal/nounou"
	"familycocon/internal/poubelles"
	"familycocon/internal/prets"
	"familycocon/internal/projets"
	"familycocon/internal/rangements"
	"familycocon/internal/reserves"
	"familycocon/internal/sondages"
	"familycocon/internal/souvenirs"
	"familycocon/internal/suivi"
	"familycocon/internal/taches"
	"familycocon/internal/tailles"
	"familycocon/internal/tududi"
	"familycocon/internal/urgence"
	"familycocon/internal/voyages"
	"familycocon/internal/wifi"
)

// brancherModules ajoute les routes de chaque module (courses, agenda…).
func brancherModules(a *appli.App) error {
	courses.Brancher(a)
	taches.Brancher(a)
	agenda.Brancher(a)
	menus.Brancher(a)
	budget.Brancher(a)
	abonnements.Brancher(a)
	enfants.Brancher(a)
	habitudes.Brancher(a)
	ecole.Brancher(a)
	covoiturage.Brancher(a)
	sondages.Brancher(a)
	reserves.Brancher(a)
	cadeaux.Brancher(a)
	inventaire.Brancher(a)
	compteurs.Brancher(a)
	prets.Brancher(a)
	poubelles.Brancher(a)
	colis.Brancher(a)
	rangements.Brancher(a)
	frais.Brancher(a)
	nounou.Brancher(a)
	medicaments.Brancher(a)
	voyages.Brancher(a)
	fetes.Brancher(a)
	souvenirs.Brancher(a)
	notes.Brancher(a)
	contacts.Brancher(a)
	fidelite.Brancher(a)
	s := suivi.Brancher(a) // échéances et carnet communs
	foyer.Brancher(a, s)
	projets.Brancher(a, s)
	urgence.Brancher(a) // socle : la fiche urgence (pas un module)
	tailles.Brancher(a) // socle : tailles et pointures
	wifi.Brancher(a)    // socle : le Wi-Fi des invités
	tududi.Brancher(a)  // socle : reprise d'une sauvegarde de Tududi
	return nil
}
