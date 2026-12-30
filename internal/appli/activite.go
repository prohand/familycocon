// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/donnees"
)

// « Ce qui s'est passé » : les nouvelles des 7 derniers jours (qui a ajouté
// un événement, fini une mission, prévu un repas…). Ce sont les textes des
// notifications, gardés en base (table journal) au moment où ils partent :
// rien de plus à écrire dans les modules.
//
// Mêmes règles que la notification : une nouvelle réservée à quelques
// membres (les parents pour une mission à valider) n'est montrée qu'à eux,
// et celle d'un module que le membre ne voit pas (budget pour un enfant,
// module caché par un parent) ne lui est pas montrée.

// joursActivite : durée de conservation des nouvelles.
const joursActivite = 7

// noterActivite : garde la nouvelle (texte non vide) et oublie celles de
// plus de 7 jours de la famille. Une erreur ne bloque rien : elle va au
// journal du serveur.
func (a *App) noterActivite(c *Contexte, module, texte, url string, pour []int64) {
	if texte == "" || c == nil || c.Famille.ID == 0 {
		return
	}
	ctx, fin := context.WithTimeout(context.Background(), 5*time.Second)
	defer fin()
	maintenant := time.Now().Unix()
	membre := sql.NullInt64{Int64: c.Membre.ID, Valid: c.Membre.ID != 0}
	if err := a.Q.AjouterJournal(ctx, donnees.AjouterJournalParams{FamilleID: c.Famille.ID, MembreID: membre, Module: module,
		Texte: texte, Url: url, Pour: destinataires(pour), Le: maintenant}); err != nil {
		a.Journal.Error("activité : nouvelle non gardée", "erreur", err)
		return
	}
	if err := a.Q.OublierJournal(ctx, donnees.OublierJournalParams{FamilleID: c.Famille.ID, Le: maintenant - joursActivite*24*3600}); err != nil {
		a.Journal.Error("activité : anciennes nouvelles", "erreur", err)
	}
}

// destinataires : « ,1,2, » (vide : toute la famille).
func destinataires(pour []int64) string {
	if len(pour) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(",")
	for _, id := range pour {
		b.WriteString(strconv.FormatInt(id, 10))
		b.WriteString(",")
	}
	return b.String()
}

// DetacherActivite : un objet qu'on supprime (adresse « /notes/3 »). Ses
// nouvelles n'ouvrent plus que le module : SQLite redonne son numéro au
// prochain objet, qui s'ouvrirait à sa place.
func DetacherActivite(ctx context.Context, q *donnees.Queries, famille int64, module, adresse string) error {
	return q.DetacherJournal(ctx, donnees.DetacherJournalParams{FamilleID: famille, Module: module, Adresse: adresse})
}

// ReserverActivite : une tâche ou une note qu'on vient de cacher (adresse
// « /taches/3 », titre) : ses nouvelles déjà écrites ne sont plus montrées
// qu'à ces membres. seul : elle est devenue privée.
func (a *App) ReserverActivite(ctx context.Context, c *Contexte, module, adresse, titre string, pour []int64, seul bool) error {
	if len(pour) == 0 {
		return nil // personne : ne jamais écrire « toute la famille »
	}
	p := donnees.ReserverJournalParams{Pour: destinataires(pour), FamilleID: c.Famille.ID, Module: module, Adresse: adresse}
	if titre != "" {
		p.Titre = "« " + titre + " »"
	}
	if seul {
		p.Seul = 1
	}
	return a.Q.ReserverJournal(ctx, p)
}

// pourMembre : ce membre voit-il cette nouvelle ?
func pourMembre(j donnees.Journal, c *Contexte) bool {
	if j.Pour != "" && !strings.Contains(j.Pour, ","+strconv.FormatInt(c.Membre.ID, 10)+",") {
		return false
	}
	if _, ok := ModuleParCle(j.Module); ok && !c.Voit(j.Module) {
		return false
	}
	return true
}

// LigneActivite : une nouvelle de la page.
type LigneActivite struct {
	Heure  string
	Texte  string
	URL    string
	Emoji  string
	Auteur *donnees.Membre
}

// JourActivite : les nouvelles d'un jour (« Aujourd'hui », « Hier », « Lundi 14 »).
type JourActivite struct {
	Titre  string
	Lignes []LigneActivite
}

func (a *App) pageActivite(w http.ResponseWriter, r *http.Request, c *Contexte) {
	ctx := r.Context()
	l, err := a.Q.LireJournal(ctx, donnees.LireJournalParams{FamilleID: c.Famille.ID, Le: time.Now().Unix() - joursActivite*24*3600})
	if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	membres, err := a.Membres(ctx, c)
	if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	parID := MembresParID(membres)
	auj := minuitDe(c.Maintenant())
	var jours []JourActivite
	for _, j := range l {
		if !pourMembre(j, c) {
			continue
		}
		quand := time.Unix(j.Le, 0).In(c.Lieu)
		titre := DateLongue(quand)
		switch int(auj.Sub(minuitDe(quand)).Hours()/24 + 0.5) {
		case 0:
			titre = "Aujourd'hui"
		case 1:
			titre = "Hier"
		}
		if len(jours) == 0 || jours[len(jours)-1].Titre != titre {
			jours = append(jours, JourActivite{Titre: titre})
		}
		ligne := LigneActivite{Heure: quand.Format("15:04"), Texte: j.Texte, URL: j.Url}
		if d, ok := ModuleParCle(j.Module); ok {
			ligne.Emoji = d.Emoji
			if ligne.URL == "" {
				ligne.URL = d.URL
			}
		}
		if j.MembreID.Valid {
			ligne.Auteur = parID[j.MembreID.Int64]
		}
		jours[len(jours)-1].Lignes = append(jours[len(jours)-1].Lignes, ligne)
	}
	a.Afficher(w, r, c, "activite", "Ce qui s'est passé", "", jours)
}
