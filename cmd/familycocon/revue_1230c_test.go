// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Serveur éteint de minuit à 5 h : les ménages de chaque jour passent quand même.
func TestRevueMenagesServeurEteintLaNuit(t *testing.T) {
	b := nouveauBanc(t)
	auj := essai.Maintenant()
	vieux := auj.AddDate(0, 0, -90)
	b.sql(`INSERT INTO fetes (id, famille_id, titre, jour, cree_le) VALUES (1, 1, 'Fête', ?, ?)`, vieux.Format("2006-01-02"), vieux.Unix())
	b.sql(`INSERT INTO fetes_invites (fete_id, nom, allergies, tel, mot, cree_le) VALUES (1, 'Zoé', 'arachides', '0600000000', 'merci', ?)`, vieux.Unix())
	b.sql(`INSERT INTO sondages (id, famille_id, question, cree_le) VALUES (1, 1, 'Pizza ?', ?)`, vieux.Unix())
	etat := func() string {
		return b.un(`SELECT (SELECT allergies || tel || mot FROM fetes_invites) || (SELECT clos_le = 0 FROM sondages)`)
	}
	jour := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, time.Local)
	b.a.TachesMinute(t.Context(), jour.Add(2*time.Hour))
	if s := etat(); s == "0" {
		t.Error("à 2 h : trop tôt")
	}
	b.a.TachesMinute(t.Context(), jour.Add(5*time.Hour))
	if s := etat(); s != "0" {
		t.Errorf("à 5 h : pas effacé (%q)", s)
	}
}
