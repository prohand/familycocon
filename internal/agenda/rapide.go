// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/phrase"
	"familycocon/internal/repetition"
)

// Ajout rapide : « Dentiste mardi 14h Léa », « Réunion jeudi 14h-16h »,
// « Vacances du 12 au 19 juillet », « Judo tous les mercredis 17h ». Le texte
// est lu par internal/phrase (commun avec les tâches), puis passe par les
// mêmes contrôles que le formulaire.

// rapideMax : caractères du texte.
const rapideMax = 160

// parMois : les répétitions de l'agenda tous les N mois.
var parMois = map[int]string{1: "mois", 2: "2mois", 3: "trimestre", 6: "semestre", 12: "an"}

// repetitionAgenda : la répétition de l'agenda qui correspond à r (faux :
// l'agenda ne l'a pas, comme « tous les 10 jours »).
func repetitionAgenda(r repetition.Regle) (string, bool) {
	switch r.Type {
	case repetition.Unique, repetition.Jour, repetition.Jours, repetition.Semaine, repetition.DeuxSemaines, repetition.Mois:
		return r.Type, true
	case repetition.JourDuMois:
		return "mois", true // à la date de l'événement
	case repetition.Tous:
		switch {
		case r.Unite == repetition.UniteMois:
			t, ok := parMois[r.N]
			return t, ok
		case r.Unite == repetition.UniteSemaines && r.N == 1:
			return repetition.Semaine, true
		case r.Unite == repetition.UniteSemaines && r.N == 2:
			return repetition.DeuxSemaines, true
		case r.Unite == repetition.UniteJours && r.N == 1:
			return repetition.Jour, true
		}
	}
	return "", false
}

// formulaireDe : le texte compris, sous la forme du formulaire (vide : il
// manque le jour).
func formulaireDe(x phrase.Comprise, maintenant time.Time) url.Values {
	auj := minuit(maintenant)
	jour := x.Date
	if jour == "" {
		switch {
		case !x.Regle.Repete():
			return nil
		case x.Regle.Type == repetition.JourDuMois:
			// Le prochain 15 (un mois sans 31 est sauté).
			j := auj
			for i := 0; j.Day() != x.Regle.N && i < 62; i++ {
				j = j.AddDate(0, 0, 1)
			}
			jour = repetition.CleJour(j)
		default:
			jour = repetition.CleJour(auj)
		}
	}
	typ, _ := repetitionAgenda(x.Regle)
	f := url.Values{"titre": {x.Titre}, "date": {jour}, "date_fin": {x.DateFin}, "repetition": {typ},
		"heure_debut": {x.Heure}, "heure_fin": {x.HeureFin}}
	// « Soirée 20h-1h » : la fin est le lendemain.
	if d, err := time.Parse("2006-01-02", jour); err == nil && x.HeureFin != "" && x.HeureFin < x.Heure && x.DateFin == "" {
		f.Set("date_fin", repetition.CleJour(d.AddDate(0, 0, 1)))
	}
	for i := 1; i <= 7; i++ {
		if x.Regle.Jours[i] {
			f.Set("rjour"+strconv.Itoa(i), "1")
		}
	}
	if x.Membre != nil {
		f.Set("membre_"+strconv.FormatInt(x.Membre.ID, 10), "1")
	}
	return f
}

// ajoutRapide : « Ajouter un événement… » en haut de l'agenda.
func (m *Module) ajoutRapide(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	texte := strings.TrimSpace(r.PostFormValue("texte"))
	if n := utf8.RuneCountInString(texte); n < 1 || n > rapideMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez l'événement et son jour (160 caractères au plus).")
		return
	}
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	maintenant := c.Maintenant()
	x := phrase.Lire(texte, maintenant, membres, phrase.Options{Agenda: true, Accepte: func(r repetition.Regle) bool {
		_, ok := repetitionAgenda(r)
		return ok
	}})
	f := formulaireDe(x, maintenant)
	if f == nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez aussi le jour : « Dentiste mardi 14h ».")
		return
	}
	s, msg := m.lireValeurs(r.Context(), f, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	m.ajouter(w, r, c, s, "Événement ajouté ✓ "+x.Resume(maintenant))
}
