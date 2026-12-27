// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"context"
	"database/sql"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// ---------- Évolution du prix ----------

// Les prélèvements déjà écrits dans le budget gardent leur montant : c'est
// l'historique des prix, sans rien noter de plus.

// changement : le prix d'aujourd'hui comparé à celui d'il y a un an (ou au
// premier prélèvement, si l'abonnement est plus récent).
type changement struct {
	Ecart int64  // en plus (ou en moins, négatif) à chaque prélèvement
	Texte string // « +3,00 € depuis le 04/01/2026 »
}

func (x changement) Hausse() bool { return x.Ecart > 0 }

// ecart : « +3,00 € », « −3,00 € ».
func ecart(n int64, devise string) string {
	if n < 0 {
		return "−" + appli.Montant(-n, devise)
	}
	return "+" + appli.Montant(n, devise)
}

// noterPrix complète les abonnements en cours dont le prix a changé.
// Treize mois : un prélèvement annuel est ainsi comparé au précédent.
func (m *Module) noterPrix(ctx context.Context, c *appli.Contexte, l []Ligne) error {
	maintenant := c.Maintenant()
	anciens, err := m.a.Q.PrixAbonnements(ctx, donnees.PrixAbonnementsParams{FamilleID: c.Famille.ID, Depuis: repetition.CleJour(maintenant.AddDate(0, -13, 0))})
	if err != nil {
		return err
	}
	par := map[int64]donnees.PrixAbonnementsRow{}
	for _, x := range anciens {
		par[x.RecurrenceID.Int64] = x
	}
	for i, x := range l {
		ancien, ok := par[x.RecurrenceID]
		if !ok || x.Resilie {
			continue
		}
		n := budget.MontantDu(recurrence(x.ListeAbonnementsRow), repetition.CleJour(maintenant)) - ancien.Montant
		if j, err := time.Parse("2006-01-02", ancien.Jour); err == nil && n != 0 {
			l[i].Prix = &changement{Ecart: n, Texte: ecart(n, c.Famille.Devise) + " depuis le " + j.Format("02/01/2006")}
		}
	}
	return nil
}

// etapePrix : un prix et le jour où il est arrivé.
type etapePrix struct {
	Date    string // « 04/01/2026 »
	Montant int64
	Ecart   string // « +3,00 € » (vide : le premier prix)
	Hausse  bool
}

// historiquePrix : les prix successifs, le plus récent d'abord. nil s'il n'a
// jamais changé, ou si le montant varie à chaque fois (« à confirmer »).
func (m *Module) historiquePrix(ctx context.Context, c *appli.Contexte, rec donnees.Recurrence) ([]etapePrix, error) {
	if rec.AConfirmer == 1 {
		return nil, nil
	}
	l, err := m.a.Q.PrixRecurrence(ctx, donnees.PrixRecurrenceParams{FamilleID: c.Famille.ID, RecurrenceID: sql.NullInt64{Int64: rec.ID, Valid: true}})
	if err != nil {
		return nil, err
	}
	// La première fois : « 2027-02-31 » (le 31 de chaque mois) tombe le 28.
	premier := rec.Debut
	if j, err := budget.Occurrence(rec.Debut, rec.Frequence, 0); err == nil {
		premier = repetition.CleJour(j)
	}
	var out []etapePrix
	for _, x := range l { // du plus ancien au plus récent
		// Avant « début » : une autre fréquence, les prix ne se comparent pas.
		if x.Jour < premier || len(out) > 0 && out[0].Montant == x.Montant {
			continue
		}
		e := etapePrix{Date: dateFin(x.Jour), Montant: x.Montant}
		if len(out) > 0 {
			n := x.Montant - out[0].Montant
			e.Ecart, e.Hausse = ecart(n, c.Famille.Devise), n > 0
		}
		out = append([]etapePrix{e}, out...)
	}
	if len(out) < 2 {
		return nil, nil
	}
	return out[:min(len(out), 12)], nil
}

// ---------- Prévenir plus tôt ----------

const (
	prevenirAuto = -1   // 15 jours avant, pour un gros montant
	joursAuto    = 15   // jours avant, en automatique
	grosMontant  = 5000 // centimes : « gros » à partir de 50
)

// delais : le choix « Prévenir aussi » du formulaire.
var delais = []struct {
	Jours int64
	Nom   string
}{
	{prevenirAuto, "Automatique"}, {0, "Non"}, {3, "3 jours avant"},
	{15, "15 jours avant"}, {30, "1 mois avant"}, {60, "2 mois avant"},
}

// delaiValide : un des choix proposés.
func delaiValide(n int64) bool {
	for _, d := range delais {
		if d.Jours == n {
			return true
		}
	}
	return false
}

// avance : combien de jours avant prévenir en plus (0 : pas de rappel en
// plus de ceux de 7 jours avant et du jour même).
func avance(prevenir, montant int64) int {
	if prevenir != prevenirAuto {
		return int(prevenir)
	}
	if montant >= grosMontant {
		return joursAuto
	}
	return 0
}
