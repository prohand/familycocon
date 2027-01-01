// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/version"
)

// Export de la famille (Ma famille › Exporter) : toutes ses données dans
// un fichier JSON, pour les garder ou les emporter ailleurs (sur un
// serveur partagé, une famille ne peut pas prendre la sauvegarde de toute
// la base). Aucun secret : ni mot de passe, ni code PIN, ni clé, ni session.
// Les notes privées des autres membres n'y sont pas, ni leur budget perso,
// leurs abonnements et projets privés.

// sectionExport : une partie du fichier (« courses_listes »…).
type sectionExport struct {
	nom  string
	lire func(ctx context.Context, q *donnees.Queries, famille, membre int64) (any, error)
}

// s : raccourci pour une requête « par famille ».
func s[T any](nom string, f func(*donnees.Queries, context.Context, int64) ([]T, error)) sectionExport {
	return sectionExport{nom: nom, lire: func(ctx context.Context, q *donnees.Queries, famille, _ int64) (any, error) {
		return f(q, ctx, famille)
	}}
}

// sm : une requête « par famille et membre » (ce qui est privé à un autre
// membre n'est pas exporté : budget perso, abonnements et projets privés).
func sm[T, P any](nom string, f func(*donnees.Queries, context.Context, P) ([]T, error), params func(famille, membre int64) P) sectionExport {
	return sectionExport{nom: nom, lire: func(ctx context.Context, q *donnees.Queries, famille, membre int64) (any, error) {
		return f(q, ctx, params(famille, membre))
	}}
}

var sectionsExport = []sectionExport{
	s("membres", (*donnees.Queries).ExportMembres),
	s("courses_listes", (*donnees.Queries).ExportListes),
	s("courses_produits", (*donnees.Queries).ExportProduits),
	s("courses_produits_connus", (*donnees.Queries).ExportProduitsConnus),
	sm("taches_categories", (*donnees.Queries).ExportCategoriesTaches, func(f, m int64) donnees.ExportCategoriesTachesParams {
		return donnees.ExportCategoriesTachesParams{FamilleID: f, Membre: m}
	}),
	sm("taches", (*donnees.Queries).ExportTaches, func(f, m int64) donnees.ExportTachesParams {
		return donnees.ExportTachesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("taches_faites", (*donnees.Queries).ExportTachesFaites, func(f, m int64) donnees.ExportTachesFaitesParams {
		return donnees.ExportTachesFaitesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("taches_sous_taches", (*donnees.Queries).ExportTachesEtapes, func(f, m int64) donnees.ExportTachesEtapesParams {
		return donnees.ExportTachesEtapesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("taches_modeles", (*donnees.Queries).ExportTachesModeles, func(f, m int64) donnees.ExportTachesModelesParams {
		return donnees.ExportTachesModelesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("taches_commentaires", (*donnees.Queries).ExportTachesCommentaires, func(f, m int64) donnees.ExportTachesCommentairesParams {
		return donnees.ExportTachesCommentairesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("taches_tours_passes", (*donnees.Queries).ExportToursPasses, func(f, m int64) donnees.ExportToursPassesParams {
		return donnees.ExportToursPassesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("habitudes", (*donnees.Queries).ExportHabitudes, func(f, m int64) donnees.ExportHabitudesParams {
		return donnees.ExportHabitudesParams{FamilleID: f, MembreID: m}
	}),
	sm("habitudes_jours", (*donnees.Queries).ExportHabitudesJours, func(f, m int64) donnees.ExportHabitudesJoursParams {
		return donnees.ExportHabitudesJoursParams{FamilleID: f, MembreID: m}
	}),
	sm("habitudes_anciennes_regles", (*donnees.Queries).ExportHabitudesAvant, func(f, m int64) donnees.ExportHabitudesAvantParams {
		return donnees.ExportHabitudesAvantParams{FamilleID: f, MembreID: m}
	}),
	s("agenda_evenements", (*donnees.Queries).ExportEvenements),
	s("agenda_participants", (*donnees.Queries).ExportEvenementsMembres),
	s("agenda_contacts", (*donnees.Queries).ExportEvenementsContacts),
	s("agenda_fois", (*donnees.Queries).ExportEvenementsFois),
	s("agenda_conducteurs", (*donnees.Queries).ExportConducteurs),
	s("absences", (*donnees.Queries).ExportAbsences),
	s("gardes", (*donnees.Queries).GardesFamille),
	s("gardes_echanges", (*donnees.Queries).EchangesFamille),
	s("agenda_abonnements", (*donnees.Queries).ExportAbonnementsIcs),
	s("menus_repas", (*donnees.Queries).ExportRepas),
	s("menus_recettes", (*donnees.Queries).ExportRecettes),
	sm("budget_operations", (*donnees.Queries).ExportOperations, func(f, m int64) donnees.ExportOperationsParams {
		return donnees.ExportOperationsParams{FamilleID: f, Membre: m}
	}),
	sm("budget_recurrences", (*donnees.Queries).ExportRecurrences, func(f, m int64) donnees.ExportRecurrencesParams {
		return donnees.ExportRecurrencesParams{FamilleID: f, Membre: m}
	}),
	sm("budget_plafonds", (*donnees.Queries).ExportBudgetPlafonds, func(f, m int64) donnees.ExportBudgetPlafondsParams {
		return donnees.ExportBudgetPlafondsParams{FamilleID: f, Membre: m}
	}),
	sm("abonnements", (*donnees.Queries).ExportAbonnements, func(f, m int64) donnees.ExportAbonnementsParams {
		return donnees.ExportAbonnementsParams{FamilleID: f, Membre: m}
	}),
	s("enfants_missions", (*donnees.Queries).ExportMissions),
	s("enfants_missions_faites", (*donnees.Queries).ExportMissionsFaites),
	s("enfants_recompenses", (*donnees.Queries).ExportRecompenses),
	s("enfants_echanges", (*donnees.Queries).ExportEchanges),
	s("enfants_etoiles_bonus", (*donnees.Queries).ExportEtoilesBonus),
	s("enfants_poche", (*donnees.Queries).ExportPoche),
	s("enfants_poche_regles", (*donnees.Queries).ExportReglesPoche),
	s("ecole_cours", (*donnees.Queries).CoursFamille),
	s("ecole_semaines", (*donnees.Queries).SemainesEcole),
	s("ecole_devoirs", (*donnees.Queries).ExportDevoirs),
	s("reserves", (*donnees.Queries).ReservesFamille),
	s("reserves_memoire", (*donnees.Queries).MemoiresReserves),
	s("reserves_sorties", (*donnees.Queries).SortiesFamille),
	s("compteurs", (*donnees.Queries).CompteursFamille),
	s("compteurs_releves", (*donnees.Queries).RelevesFamille),
	s("prets", (*donnees.Queries).ExportPrets),
	s("poubelles", (*donnees.Queries).PoubellesFamille),
	// Colis : sans les cadeaux notés par les autres.
	sm("colis", (*donnees.Queries).ColisVisibles, func(f, m int64) donnees.ColisVisiblesParams {
		return donnees.ColisVisiblesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	s("rangements", (*donnees.Queries).ExportRangements),
	s("fetes", (*donnees.Queries).ExportFetes), // sans le lien secret
	s("fetes_invites", (*donnees.Queries).ExportInvites),
	s("activites", (*donnees.Queries).ActivitesFamille),
	s("covoiturages", (*donnees.Queries).ExportCovoiturages), // sans le lien secret
	s("covoiturages_familles", (*donnees.Queries).FamillesCovoiturages),
	s("covoiturages_fois", (*donnees.Queries).FoisCovoiturages),
	s("inventaire", (*donnees.Queries).InventaireFamille),
	s("souvenirs", (*donnees.Queries).SouvenirsFamille),
	s("ecole_papiers", (*donnees.Queries).ExportPapiersEcole),
	s("frais", (*donnees.Queries).ExportFrais),
	s("frais_retours", (*donnees.Queries).ExportFraisRetours),
	s("partages", (*donnees.Queries).PartagesFamille),
	s("partages_lignes", (*donnees.Queries).ExportPartagesLignes),
	s("nounous", (*donnees.Queries).NounousFamille),
	s("nounous_heures", (*donnees.Queries).ExportNounousHeures),
	s("allergies", (*donnees.Queries).AllergiesFamille),
	s("tailles", (*donnees.Queries).TaillesFamille),
	s("wifi", (*donnees.Queries).ExportWifi), // sans la clé
	s("medicaments", (*donnees.Queries).MedicamentsFamille),
	s("medicaments_prises", (*donnees.Queries).ExportPrises),
	// Cadeaux : sans les surprises prévues pour ce membre, ni qui a réservé
	// quoi dans sa liste.
	sm("cadeaux", (*donnees.Queries).CadeauxVisibles, func(f, m int64) donnees.CadeauxVisiblesParams {
		return donnees.CadeauxVisiblesParams{FamilleID: f, Membre: m}
	}),
	s("voyages", (*donnees.Queries).VoyagesFamille),
	s("voyages_membres", (*donnees.Queries).VoyageursFamille),
	s("voyages_reservations", (*donnees.Queries).ExportResas),
	s("voyages_valise", (*donnees.Queries).ExportValises),
	s("sondages", (*donnees.Queries).SondagesFamille),
	s("sondages_choix", (*donnees.Queries).ChoixSondages),
	s("sondages_votes", (*donnees.Queries).ExportSondagesVotes),
	s("notes_categories", (*donnees.Queries).ExportCategoriesNotes),
	{nom: "notes", lire: func(ctx context.Context, q *donnees.Queries, famille, membre int64) (any, error) {
		return q.ExportNotes(ctx, donnees.ExportNotesParams{FamilleID: famille, AuteurID: sql.NullInt64{Int64: membre, Valid: true}})
	}},
	s("contacts", (*donnees.Queries).ExportContacts),
	s("urgence", (*donnees.Queries).ExportUrgence),
	s("urgence_sante", (*donnees.Queries).ExportUrgenceSante),
	s("cartes_fidelite", (*donnees.Queries).ExportCartes),
	s("vehicules", (*donnees.Queries).ExportVehicules),
	s("animaux", (*donnees.Queries).ExportAnimaux),
	s("garanties", (*donnees.Queries).GarantiesFamille),
	s("papiers", (*donnees.Queries).ExportPapiers),
	s("sante_mesures", (*donnees.Queries).ExportMesures),
	s("echeances", (*donnees.Queries).ExportEcheances),
	sm("carnet", (*donnees.Queries).ExportCarnet, func(f, m int64) donnees.ExportCarnetParams {
		return donnees.ExportCarnetParams{FamilleID: f, Membre: m}
	}),
	sm("projets", (*donnees.Queries).ExportProjets, func(f, m int64) donnees.ExportProjetsParams {
		return donnees.ExportProjetsParams{FamilleID: f, Membre: m}
	}),
	sm("pieces_jointes", (*donnees.Queries).ExportJoints, func(f, m int64) donnees.ExportJointsParams {
		return donnees.ExportJointsParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("photos_notes", (*donnees.Queries).ExportPhotosNotes, func(f, m int64) donnees.ExportPhotosNotesParams {
		return donnees.ExportPhotosNotesParams{FamilleID: f, Membre: sql.NullInt64{Int64: m, Valid: true}}
	}),
	sm("photos_carnet", (*donnees.Queries).ExportPhotosCarnet, func(f, m int64) donnees.ExportPhotosCarnetParams {
		return donnees.ExportPhotosCarnetParams{FamilleID: f, Membre: m}
	}),
	sm("projets_etapes", (*donnees.Queries).ExportProjetEtapes, func(f, m int64) donnees.ExportProjetEtapesParams {
		return donnees.ExportProjetEtapesParams{FamilleID: f, Membre: m}
	}),
	sm("projets_versements", (*donnees.Queries).ExportVersements, func(f, m int64) donnees.ExportVersementsParams {
		return donnees.ExportVersementsParams{FamilleID: f, Membre: m}
	}),
	// Corbeille : sans les notes privées des autres.
	sm("corbeille", (*donnees.Queries).ExportCorbeille, func(f, m int64) donnees.ExportCorbeilleParams {
		return donnees.ExportCorbeilleParams{FamilleID: f, Membre: m}
	}),
}

// exporter : le fichier, écrit section par section (pas tout en mémoire).
func (a *App) exporter(w http.ResponseWriter, r *http.Request, c *Contexte) {
	EnvoiLong(w)
	ctx := r.Context()
	nomFichier := "familycocon-" + time.Now().In(c.Lieu).Format("2006-01-02") + ".json"
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+nomFichier+`"`)
	entete, _ := json.Marshal(map[string]any{
		"format": "familycocon-export", "version": 1, "logiciel": version.Version,
		"exporte_le": time.Now().UTC().Format(time.RFC3339),
		"famille":    map[string]string{"nom": c.Famille.Nom, "fuseau": c.Famille.Fuseau, "devise": c.Famille.Devise},
	})
	// L'en-tête sans son « } » final : les sections suivent.
	_, _ = w.Write(entete[:len(entete)-1])
	for _, sec := range sectionsExport {
		lignes, err := sec.lire(ctx, a.Q, c.Famille.ID, c.Membre.ID)
		if err != nil {
			// Réponse déjà commencée : on ne peut plus changer le statut.
			a.Journal.Error("export : section illisible", "section", sec.nom, "erreur", err)
			_, _ = w.Write([]byte(`,"erreur":"export incomplet"}`))
			return
		}
		b, err := json.Marshal(lignes)
		if err != nil {
			a.Journal.Error("export", "section", sec.nom, "erreur", err)
			_, _ = w.Write([]byte(`,"erreur":"export incomplet"}`))
			return
		}
		_, _ = w.Write([]byte("," + strconv.Quote(sec.nom) + ":"))
		_, _ = w.Write(b)
	}
	_, _ = w.Write([]byte("}\n"))
	a.Journal.Info("export de la famille", "famille", c.Famille.ID, "par", c.Membre.ID)
}
