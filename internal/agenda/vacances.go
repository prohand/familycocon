// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Jours fériés et vacances scolaires : montrés en étiquette du jour (pas
// comme des événements).
//
//   - Jours fériés : calculés ici, sans internet (France, ou Alsace-Moselle
//     avec le Vendredi saint et la Saint-Étienne).
//   - Vacances : l'agenda officiel (.ics) du ministère pour la zone choisie.
//     C'est un agenda externe de genre « vacances » : relu toutes les 6 heures,
//     avec les mêmes protections (abonnements.go). Les dates des années
//     suivantes arrivent donc toutes seules.

// genreVacances : agenda_abonnements.genre d'un calendrier scolaire.
const genreVacances = "vacances"

// zonesVacances : les calendriers officiels proposés.
var zonesVacances = []struct{ Cle, Nom, Fichier string }{
	{"a", "Zone A", "Zone-A.ics"},
	{"b", "Zone B", "Zone-B.ics"},
	{"c", "Zone C", "Zone-C.ics"},
	{"corse", "Corse", "Corse.ics"},
}

// adresseVacances : dossier des calendriers (données ouvertes du ministère
// de l'Éducation nationale). Variable : les tests mettent un faux serveur.
var adresseVacances = "https://fr.ftp.opendatasoft.com/openscol/fr-en-calendrier-scolaire/"

// choixFeries : valeurs de familles.feries.
var choixFeries = []struct{ Cle, Nom string }{{"france", "France"}, {"alsace", "Alsace-Moselle"}, {"", "Ne pas montrer"}}

// paques : le dimanche de Pâques (calcul de Meeus, calendrier grégorien).
func paques(an int) time.Time {
	a, b, c := an%19, an/100, an%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return time.Date(an, time.Month(n/31), n%31+1, 0, 0, 0, 0, time.UTC)
}

// Ferie : le nom du jour férié, « » si ce jour n'en est pas un.
func Ferie(j time.Time, choix string) string {
	if choix != "france" && choix != "alsace" {
		return ""
	}
	j = time.Date(j.Year(), j.Month(), j.Day(), 0, 0, 0, 0, time.UTC)
	switch j.Format("01-02") {
	case "01-01":
		return "Jour de l'an"
	case "05-01":
		return "Fête du Travail"
	case "05-08":
		return "Victoire 1945"
	case "07-14":
		return "Fête nationale"
	case "08-15":
		return "Assomption"
	case "11-01":
		return "Toussaint"
	case "11-11":
		return "Armistice"
	case "12-25":
		return "Noël"
	case "12-26":
		if choix == "alsace" {
			return "Saint-Étienne"
		}
	}
	switch int(j.Sub(paques(j.Year())).Hours() / 24) {
	case -2:
		if choix == "alsace" {
			return "Vendredi saint"
		}
	case 1:
		return "Lundi de Pâques"
	case 39:
		return "Ascension"
	case 50:
		return "Lundi de Pentecôte"
	}
	return ""
}

// vacances : le nom des vacances de chaque jour de [debut, fin[.
func (m *Module) vacances(ctx context.Context, c *appli.Contexte, debut, fin time.Time) (map[string]string, error) {
	l, err := m.a.Q.VacancesPeriode(ctx, donnees.VacancesPeriodeParams{FamilleID: c.Famille.ID, FinPeriode: fin.Unix(), DebutPeriode: debut.Unix()})
	if err != nil {
		return nil, err
	}
	noms := map[string]string{}
	for _, e := range l {
		// Rentrée des enseignants : pas des vacances d'élève.
		if strings.Contains(e.Titre, "nseignant") {
			continue
		}
		o := Occurrence{Debut: c.Heure(e.Debut), Fin: c.Heure(e.Fin)}
		// De jour en jour, mais seulement ceux de ces vacances (un covoiturage
		// demande deux ans d'un coup).
		j := debut
		if d := minuit(o.Debut); d.After(j) {
			j = d
		}
		for ; j.Before(fin) && !j.After(o.Fin); j = j.AddDate(0, 0, 1) {
			if cle := repetition.CleJour(j); noms[cle] == "" && chevauche(o.Debut, o.Fin, j, j.AddDate(0, 0, 1)) {
				noms[cle] = e.Titre
			}
		}
	}
	return noms, nil
}

// conges : les jours sans école (vacances et jours fériés), pour l'emploi du
// temps des enfants.
func (m *Module) conges(ctx context.Context, c *appli.Contexte, debut, fin time.Time) (map[string]string, error) {
	noms, err := m.vacances(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	for j := debut; j.Before(fin); j = j.AddDate(0, 0, 1) {
		if f := Ferie(j, c.Famille.Feries); f != "" {
			noms[repetition.CleJour(j)] = f
		}
	}
	return noms, nil
}

// mentions : ce qui est écrit à côté de la date, sur l'accueil et le tableau
// de cuisine (« 🎉 Noël », « 🏖️ Vacances de Noël »).
func (m *Module) mentions(ctx context.Context, c *appli.Contexte) []string {
	j := minuit(c.Maintenant())
	var out []string
	if f := Ferie(j, c.Famille.Feries); f != "" {
		out = append(out, "🎉 "+f)
	}
	v, err := m.vacances(ctx, c, j, j.AddDate(0, 0, 1))
	if err != nil {
		m.a.Journal.Error("vacances du jour", "erreur", err)
		return out
	}
	if n := v[repetition.CleJour(j)]; n != "" {
		out = append(out, "🏖️ "+n)
	}
	abs, err := m.a.AbsencesDepuis(ctx, c.Famille.ID, repetition.CleJour(j))
	if err != nil {
		m.a.Journal.Error("absences du jour", "erreur", err)
		return out
	}
	if len(abs) == 0 {
		return out
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return out
	}
	l := absents(c, abs.Du(repetition.CleJour(j)), appli.MembresParID(membres))
	// Toute la famille en voyage : le nom du voyage, une seule fois.
	if len(l) > 1 && len(l) == len(membres) && l[0].Motif != "" && !slices.ContainsFunc(l, func(x absent) bool { return !x.VoyageID.Valid || x.VoyageID != l[0].VoyageID }) {
		return append(out, "🧳 "+l[0].Motif)
	}
	for _, x := range l {
		out = append(out, "🧳 sans "+x.Membre.Nom)
	}
	return out
}

// reglerVacances : la zone et les jours fériés, choisis par un parent.
func (m *Module) reglerVacances(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	zone, feries := r.PostFormValue("zone"), r.PostFormValue("feries")
	i := slices.IndexFunc(zonesVacances, func(z struct{ Cle, Nom, Fichier string }) bool { return z.Cle == zone })
	if (zone != "" && i < 0) || !slices.ContainsFunc(choixFeries, func(x struct{ Cle, Nom string }) bool { return x.Cle == feries }) {
		m.a.Echec(w, r, http.StatusBadRequest, "Choix inconnu.")
		return
	}
	l, err := m.a.Q.AbonnementsIcs(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var lien string
	if i >= 0 {
		lien = adresseVacances + zonesVacances[i].Fichier
	}
	deja := false
	var nouveau *donnees.AgendaAbonnement
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ReglerFeries(ctx, donnees.ReglerFeriesParams{Feries: feries, ID: c.Famille.ID}); err != nil {
			return err
		}
		// Une seule zone : l'ancienne part, avec ses dates à venir.
		var anciennes []int64
		for _, ab := range l {
			if ab.Genre != genreVacances {
				continue
			}
			if ab.Url == lien {
				deja = true
				continue
			}
			anciennes = append(anciennes, ab.ID)
		}
		if lien != "" && !deja {
			ab, err := q.CreerAbonnementIcs(ctx, donnees.CreerAbonnementIcsParams{FamilleID: c.Famille.ID, Nom: "Vacances scolaires, " + zonesVacances[i].Nom,
				Url: lien, Genre: genreVacances, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
			if err != nil {
				return err
			}
			nouveau = &ab
		}
		for _, id := range anciennes {
			if nouveau != nil {
				if err := q.GarderVacancesPassees(ctx, donnees.GarderVacancesPasseesParams{Nouveau: sql.NullInt64{Int64: nouveau.ID, Valid: true},
					Ancien: sql.NullInt64{Int64: id, Valid: true}, Maintenant: time.Now().Unix()}); err != nil {
					return err
				}
			}
			if err := q.SupprimerAbonnementIcs(ctx, donnees.SupprimerAbonnementIcsParams{ID: id, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if nouveau != nil {
		m.relireEtDire(w, r, c, *nouveau)
		return
	}
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, "/agenda/abonnements")
}
