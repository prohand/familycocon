// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Quelle fois d'une tâche est en cours, et pour quel jour ?
//
// Trois choses comptent :
//   - la règle de répétition (internal/repetition) ;
//   - pour « 3 mois après la dernière fois », la dernière fois où elle a été
//     faite : l'échéance suivante en dépend ;
//   - le report (« Demain ») : une tâche « une fois » change de date
//     (date_rappel) ; pour une tâche qui revient, seule la fois reportée est
//     décalée (reporte_cle, reporte_au, reporte_heure), la suite ne bouge pas.
//
// Tout le module passe par passageDuJour : liste, accueil, coche, rappels.

// passage : la fois d'une tâche qui compte un jour donné.
type passage struct {
	Cle    string // clé de l'occurrence (table taches_faites)
	AFaire bool   // on peut la cocher (faux : pas prévue ce jour-là)
	AVenir bool   // prévue un autre jour, plus tard
	Jour   string // jour précis où elle est prévue (« 2026-12-24 » ; vide : aucun)
	Numero int64  // rang de l'occurrence (tour de rôle)
	// Reporte : c'est la fois décalée par « Reporter ».
	Reporte bool
}

// enRetard : prévue un jour précis, déjà passé (si elle n'est pas faite).
func (p passage) enRetard(jour time.Time) bool {
	return p.AFaire && !p.AVenir && p.Jour != "" && p.Jour < repetition.CleJour(jour)
}

// derniere : la dernière fois où une tâche a été faite (règle « après la
// dernière fois »), et combien de fois en tout.
type derniere struct {
	Nombre    int64
	Jour, Cle string
}

// dernieresFaites : par tâche, pour les tâches « … après la dernière fois »
// de la famille (tache : une seule ; 0 : toutes).
func (m *Module) dernieresFaites(ctx context.Context, famille, tache int64, lieu *time.Location) (map[int64]derniere, error) {
	l, err := m.a.Q.DernieresFaites(ctx, donnees.DernieresFaitesParams{FamilleID: famille, TacheID: tache})
	if err != nil {
		return nil, err
	}
	return lireDernieres(l, lieu), nil
}

func lireDernieres(l []donnees.DernieresFaitesRow, lieu *time.Location) map[int64]derniere {
	out := make(map[int64]derniere, len(l))
	for _, x := range l {
		out[x.TacheID] = derniere{Nombre: x.Nombre, Cle: x.Occurrence, Jour: repetition.CleJour(time.Unix(x.FaitLe, 0).In(lieu))}
	}
	return out
}

// passageDe : la fois en cours d'une tâche, aujourd'hui.
func (m *Module) passageDe(ctx context.Context, c *appli.Contexte, t donnees.Tache) (passage, error) {
	regle := repetition.Lire(t.Repetition)
	var d derniere
	if regle.Type == repetition.Apres {
		l, err := m.dernieresFaites(ctx, c.Famille.ID, t.ID, c.Lieu)
		if err != nil {
			return passage{}, err
		}
		d = l[t.ID]
	}
	return passageDuJour(t, regle, c.Maintenant(), d), nil
}

// passageRegle : la fois prévue par la règle, sans report.
func passageRegle(t donnees.Tache, regle repetition.Regle, jour time.Time, d derniere) passage {
	auj := repetition.CleJour(jour)
	switch regle.Type {
	case repetition.Unique:
		return passage{Cle: repetition.CleUnique, AFaire: true, Jour: t.DateRappel, AVenir: t.DateRappel > auj}
	case repetition.JourDuMois, repetition.Tous:
		debut, commence := regle.Debut(jour)
		if !commence {
			debut = regle.Suivant(jour)
		}
		return passage{Cle: regle.CleDebut(debut), AFaire: true, AVenir: !commence,
			Jour: repetition.CleJour(debut), Numero: regle.Numero(debut)}
	case repetition.Apres:
		// Faite aujourd'hui : elle reste montrée (cochée) jusqu'à demain.
		if d.Nombre > 0 && d.Jour == auj {
			return passage{Cle: d.Cle, AFaire: true, Jour: auj, Numero: d.Nombre - 1}
		}
		prevu := echeanceApres(regle, d, jour)
		// La clé compte les fois : décocher la dernière redonne la même.
		return passage{Cle: "a" + strconv.FormatInt(d.Nombre, 10), AFaire: true, AVenir: prevu > auj, Jour: prevu, Numero: d.Nombre}
	}
	cle, aFaire := regle.Occurrence(jour)
	return passage{Cle: cle, AFaire: aFaire, Numero: regle.Numero(jour)}
}

// echeanceApres : le jour prévu d'une tâche « … après la dernière fois »
// (jamais faite : le premier jour choisi, qui sert aussi de « pas avant »).
func echeanceApres(regle repetition.Regle, d derniere, jour time.Time) string {
	prevu := regle.Depuis
	if d.Nombre > 0 {
		if x, err := time.ParseInLocation(formatDate, d.Jour, jour.Location()); err == nil {
			prevu = max(prevu, repetition.CleJour(regle.Plus(x, 1)))
		}
	}
	return prevu
}

// passageDuJour : la fois en cours ce jour-là, report compris.
func passageDuJour(t donnees.Tache, regle repetition.Regle, jour time.Time, d derniere) passage {
	p := passageRegle(t, regle, jour, d)
	if t.ReporteAu == "" || !regle.Repete() {
		return p
	}
	auj := repetition.CleJour(jour)
	switch {
	case p.Cle == t.ReporteCle:
		p.AFaire = true
	case regle.Type == repetition.Jours && !p.AFaire && reportEncoreValable(t, regle, jour):
		// Certains jours : la fois de lundi, reportée à mardi (où la règle
		// ne prévoit rien). Elle garde le numéro de son jour (tour de rôle).
		p.Cle, p.AFaire = t.ReporteCle, true
		if x, err := time.ParseInLocation(formatDate, t.ReporteCle, jour.Location()); err == nil {
			p.Numero = regle.Numero(x)
		}
	default:
		return p // la fois suivante est arrivée : le report ne compte plus
	}
	p.Jour, p.AVenir, p.Reporte = t.ReporteAu, t.ReporteAu > auj, true
	return p
}

// reportEncoreValable : aucune autre fois n'a été prévue depuis le jour du
// report (règle « certains jours » : elle revient au plus tard en 7 jours).
func reportEncoreValable(t donnees.Tache, regle repetition.Regle, jour time.Time) bool {
	j, err := time.ParseInLocation(formatDate, t.ReporteAu, jour.Location())
	if err != nil {
		return false
	}
	for i := 0; i < 7; i++ {
		if j.After(jour) {
			return true
		}
		if cle, prevu := regle.Occurrence(j); prevu && cle != t.ReporteCle {
			return false
		}
		j = j.AddDate(0, 0, 1)
	}
	return false
}

// texteQuand : le jour et l'heure d'une tâche, sur sa ligne (« ⏰ 18:00 »,
// « ⏰ 28/11 à 18:00 », « 📅 demain », « 📅 15/01 · ⏰ 18:00 »).
func texteQuand(t donnees.Tache, regle repetition.Regle, p passage, maintenant time.Time) string {
	if !regle.Repete() && (t.Rappel != "" || t.DateRappel == "") {
		return texteRappel(t, maintenant)
	}
	heure := t.Rappel
	var s string
	if j, err := time.Parse(formatDate, p.Jour); err == nil {
		s = "📅 " + appli.JourProche(j, maintenant)
		if p.Reporte {
			s = "⏩ " + appli.JourProche(j, maintenant)
			if p.Jour == repetition.CleJour(maintenant) && t.ReporteHeure != "" {
				heure = t.ReporteHeure
			}
		}
	}
	if heure != "" {
		if s != "" {
			s += " · "
		}
		s += "⏰ " + heure
	}
	return s
}

// --- Reporter ---

// heureSoir : l'heure du rappel de « Ce soir ».
const heureSoir = "19:00"

// choixReport : un bouton « Reporter ».
type choixReport struct {
	Cle, Texte string
	jour       time.Time
}

// choixReports : où l'on peut reporter cette fois. « Ce soir » jusqu'à
// 18 h 30, « Demain », puis « Ce week-end » (du lundi au jeudi) ou « Lundi »
// (vendredi et samedi). Un jour où la tâche revient de toute façon n'est pas
// proposé (reporter à demain une tâche de chaque jour n'a pas de sens).
func choixReports(regle repetition.Regle, p passage, maintenant time.Time) []choixReport {
	if !p.AFaire {
		return nil
	}
	auj := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())
	if p.AVenir {
		return []choixReport{{"aujourdhui", "Aujourd'hui", auj}}
	}
	var out []choixReport
	if maintenant.Format(formatHeure) < "18:30" {
		out = append(out, choixReport{"soir", "Ce soir", auj})
	}
	n := repetition.NumeroJour(auj)
	jours := []choixReport{{"demain", "Demain", auj.AddDate(0, 0, 1)}}
	switch {
	case n <= 4:
		jours = append(jours, choixReport{"weekend", "Ce week-end", auj.AddDate(0, 0, 6-n)})
	case n <= 6:
		jours = append(jours, choixReport{"lundi", "Lundi", auj.AddDate(0, 0, 8-n)})
	}
	for _, x := range jours {
		if !revientAvant(regle, p.Cle, auj, x.jour) {
			out = append(out, x)
		}
	}
	return out
}

// revientAvant : une autre fois est-elle prévue après auj, au plus tard le
// jour cible (quelques jours plus tard) ?
func revientAvant(regle repetition.Regle, cle string, auj, cible time.Time) bool {
	if !regle.Repete() || regle.Type == repetition.Apres {
		return false
	}
	for j := auj.AddDate(0, 0, 1); !j.After(cible); j = j.AddDate(0, 0, 1) {
		if k, prevu := regle.Occurrence(j); prevu && k != cle {
			return true
		}
	}
	return false
}

// limiteReport : peut-on reporter cette fois à une date au choix, et jusqu'à
// quand (vide : sans limite) ? Une tâche qui revient ne dépasse pas la veille
// de sa fois suivante.
func limiteReport(regle repetition.Regle, p passage, maintenant time.Time) (string, bool) {
	if !p.AFaire {
		return "", false
	}
	if !regle.Repete() || regle.Type == repetition.Apres {
		return "", true
	}
	auj := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())
	var suivante time.Time
	if regle.Datee() {
		suivante = regle.Suivant(auj)
		if regle.CleDebut(suivante) == p.Cle { // pas encore commencée
			suivante = regle.Suivant(suivante)
		}
	} else {
		// Au plus tard dans un mois (« chaque mois »).
		for i := 1; i <= 31 && suivante.IsZero(); i++ {
			j := auj.AddDate(0, 0, i)
			if cle, prevu := regle.Occurrence(j); prevu && cle != p.Cle {
				suivante = j
			}
		}
		if suivante.IsZero() {
			return "", false
		}
	}
	dernier := suivante.AddDate(0, 0, -1)
	return repetition.CleJour(dernier), dernier.After(auj)
}

// lireReport : le choix envoyé, un des boutons ou une date (« quand » :
// « date »). Faux : pas possible pour cette fois.
func lireReport(quand, date string, regle repetition.Regle, p passage, maintenant time.Time) (choixReport, bool) {
	if quand != "date" {
		for _, x := range choixReports(regle, p, maintenant) {
			if x.Cle == quand {
				return x, true
			}
		}
		return choixReport{}, false
	}
	j, err := time.ParseInLocation(formatDate, date, maintenant.Location())
	dernier, ok := limiteReport(regle, p, maintenant)
	if err != nil || !ok || j.Year() > 2200 || date <= repetition.CleJour(maintenant) || (dernier != "" && date > dernier) {
		return choixReport{}, false
	}
	return choixReport{Cle: "date", jour: j}, true
}

// cleSoir (reporte_cle) : tâche « une fois » reportée à « Ce soir ».
const cleSoir = "soir"

// reporter : « Ce soir », « Demain », « Ce week-end »… Les mêmes droits que
// pour changer la date dans le formulaire : un parent, ou qui a créé la tâche.
func (m *Module) reporter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	if !modifiable(c, t) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créée) peut la reporter.")
		return
	}
	p, err := m.passageDe(ctx, c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if _, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle}); err == nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche est déjà faite.")
		return
	}
	maintenant := c.Maintenant()
	regle := repetition.Lire(t.Repetition)
	x, ok := lireReport(r.PostFormValue("quand"), r.PostFormValue("date"), regle, p, maintenant)
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Ce report n'est pas possible pour cette tâche.")
		return
	}
	jour, soir := repetition.CleJour(x.jour), x.Cle == "soir"
	n := donnees.ReporterTacheParams{DateRappel: t.DateRappel, Rappel: t.Rappel, ID: t.ID, FamilleID: c.Famille.ID}
	if regle.Repete() {
		n.ReporteCle, n.ReporteAu = p.Cle, jour
		if soir {
			n.ReporteHeure = heureSoir
		}
	} else {
		// « Une fois » : la date et l'heure de la tâche changent. L'heure d'avant
		// « Ce soir » est gardée à côté (reporte_heure), pour la remettre si on
		// la reporte encore.
		n.DateRappel = jour
		if t.ReporteCle == cleSoir {
			n.Rappel = t.ReporteHeure
		}
		if soir {
			n.ReporteCle, n.ReporteHeure, n.Rappel = cleSoir, n.Rappel, heureSoir
		}
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if soir {
			// Déjà rappelée ce matin : elle peut l'être encore ce soir.
			if err := q.OublierRappelTache(ctx, donnees.OublierRappelTacheParams{TacheID: t.ID, Jour: jour}); err != nil {
				return err
			}
		}
		return q.ReporterTache(ctx, n)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	texte := fmt.Sprintf("Reportée à %s ⏩", appli.JourProche(x.jour, maintenant))
	if x.jour.After(maintenant.AddDate(0, 0, 1)) {
		texte = "Reportée au " + appli.DateCourte(x.jour, maintenant) + " ⏩"
	}
	switch x.Cle {
	case "soir":
		texte = "Rappel ce soir à " + heureSoir + " ⏰"
	case "weekend":
		texte = "Reportée à ce week-end ⏩"
	case "lundi":
		texte = "Reportée à lundi ⏩"
	case "aujourdhui":
		texte = "À faire aujourd'hui ✓"
	}
	appli.Notifier(w, texte, false)
	m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
}
