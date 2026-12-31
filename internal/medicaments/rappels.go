// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"context"
	"database/sql"
	"errors"
	"html/template"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Hors de la page : rappels à l'heure, boîte à racheter, accueil, recherche.

const (
	// moduleRappels : l'interrupteur « Rappels » de Moi › Notifications.
	moduleRappels = "rappels"
	// fenetreRappel : rattrapage si le serveur était arrêté.
	fenetreRappel = 15 * time.Minute
)

// aRappeler : la prise qui vient de passer (la dernière, si plusieurs), pas
// encore rappelée. ici : à l'heure de la famille. La veille compte aussi :
// serveur arrêté à 23 h 50, reparti juste après minuit.
func aRappeler(x donnees.Medicament, ici time.Time) (jour, heure string, ok bool) {
	for _, n := range []int{-1, 0} {
		j := time.Date(ici.Year(), ici.Month(), ici.Day()+n, 0, 0, 0, 0, ici.Location())
		cle := repetition.CleJour(j)
		for _, h := range prevues(x, cle) {
			t, err := time.Parse("15:04", h)
			if err != nil {
				continue
			}
			cible := time.Date(j.Year(), j.Month(), j.Day(), t.Hour(), t.Minute(), 0, 0, ici.Location())
			// Ajouté pendant la minute de la prise : elle est rappelée aussi.
			if !ici.Before(cible) && ici.Sub(cible) <= fenetreRappel && x.CreeLe < cible.Unix()+60 && x.Rappele < cle+" "+h {
				jour, heure, ok = cle, h, true
			}
		}
	}
	return jour, heure, ok
}

// priseDue : une prise à rappeler, et la ligne de sa notification.
type priseDue struct {
	texte   string
	famille int64
	cle     donnees.PriseNoteeParams
}

// aDonner : les lignes des prises pas encore cochées. Relu avant un nouvel
// essai : un médicament donné, arrêté ou supprimé entre-temps, ou dont l'heure
// a changé, n'est jamais redemandé.
func (m *Module) aDonner(ctx context.Context, l []priseDue) string {
	var t []string
	for _, x := range l {
		md, err := m.a.Q.MedicamentParID(ctx, donnees.MedicamentParIDParams{ID: x.cle.MedicamentID, FamilleID: x.famille})
		if errors.Is(err, sql.ErrNoRows) ||
			err == nil && (md.Au != "" && md.Au < x.cle.Jour || !slices.Contains(strings.Split(md.Heures, ","), x.cle.Heure)) {
			continue
		}
		if n, err := m.a.Q.PriseNotee(ctx, x.cle); err != nil || n == 0 {
			t = append(t, x.texte)
		}
	}
	return strings.Join(t, "\n")
}

// envoyerRappels : chaque minute, les prises arrivées à leur heure et pas
// encore cochées, aux parents. Une seule notification par famille.
func (m *Module) envoyerRappels(ctx context.Context, maintenant time.Time) {
	l, err := m.a.Q.MedicamentsARappeler(ctx)
	if err != nil {
		m.a.Journal.Error("rappels des médicaments", "erreur", err)
		return
	}
	lieux := map[string]*time.Location{}
	prises := map[int64][]priseDue{}
	for _, x := range l {
		lieu, ok := lieux[x.Fuseau]
		if !ok {
			if lieu, err = time.LoadLocation(x.Fuseau); err != nil {
				lieu = time.UTC
			}
			lieux[x.Fuseau] = lieu
		}
		ici := maintenant.In(lieu)
		md := donnees.Medicament{ID: x.ID, Heures: x.Heures, TousLes: x.TousLes, Du: x.Du, Au: x.Au, CreeLe: x.CreeLe, Rappele: x.Rappele}
		jour, heure, ok := aRappeler(md, ici)
		if !ok {
			continue
		}
		if n, err := m.a.Q.PriseNotee(ctx, donnees.PriseNoteeParams{MedicamentID: x.ID, Jour: jour, Heure: heure}); err != nil || n > 0 {
			continue // déjà prise
		}
		// Marqué d'abord : jamais deux fois.
		if n, err := m.a.Q.MarquerRappelMedicament(ctx, donnees.MarquerRappelMedicamentParams{Quand: jour + " " + heure, ID: x.ID}); err != nil || n == 0 {
			if err != nil {
				m.a.Journal.Error("rappel d'un médicament", "medicament", x.ID, "erreur", err)
			}
			continue
		}
		t := "💊 " + heure + " · " + x.Prenom + " : " + x.Nom
		if x.Dose != "" {
			t += " (" + x.Dose + ")"
		}
		prises[x.FamilleID] = append(prises[x.FamilleID], priseDue{texte: t, famille: x.FamilleID, cle: donnees.PriseNoteeParams{MedicamentID: x.ID, Jour: jour, Heure: heure}})
	}
	for famille, l := range prises {
		membres, err := m.a.Q.MembresDeFamille(ctx, famille)
		if err != nil {
			m.a.Journal.Error("rappel des médicaments : parents illisibles", "erreur", err)
			continue
		}
		var parents []int64
		for _, mb := range membres {
			if mb.Role == appli.RoleParent {
				parents = append(parents, mb.ID)
			}
		}
		if len(parents) > 0 { // jamais une liste vide : elle voudrait dire « toute la famille »
			m.a.RappelerDepuis(ctx, famille, moduleRappels, mod, m.aDonner(ctx, l), "/medicaments", parents,
				appli.Validite{Texte: func(ctx context.Context) string { return m.aDonner(ctx, l) }})
		}
	}
}

// menage : une fois par jour, les vieilles prises.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if err := m.a.Q.OublierPrises(ctx, repetition.CleJour(maintenant.AddDate(0, 0, -joursPrises))); err != nil {
		m.a.Journal.Warn("médicaments : ménage", "erreur", err)
	}
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	v, err := m.accueil.Lire(c, func() (*vue, error) { return m.vue(ctx, c) })
	if err != nil {
		return appli.Resume{}
	}
	bas := 0
	for _, x := range v.Lignes {
		if x.Bas {
			bas++
		}
	}
	switch {
	case v.Reste > 0:
		return appli.Resume{Info: appli.Pluriel(v.Reste, "prise à cocher", "prises à cocher"), Badge: v.Reste}
	case bas > 0:
		return appli.Resume{Info: "À racheter bientôt", Badge: bas}
	case len(v.Prises) > 0:
		return appli.Resume{Info: "Tout est pris ✓"}
	case len(v.Lignes) > 0:
		return appli.Resume{Info: "Rien aujourd'hui"}
	}
	return appli.Resume{Info: "Prises et rappels", Vide: len(v.Termines) == 0}
}

// blocAccueil : les prises pas encore cochées du jour.
func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	if !c.EstParent() {
		return "", nil
	}
	commune, err := m.accueil.Lire(c, func() (*vue, error) { return m.vue(ctx, c) })
	if err != nil || commune.Reste == 0 {
		return "", err
	}
	v := *commune // la tuile lit la même : on n'y touche pas
	v.DeLAccueil = true
	v.Prises = slices.DeleteFunc(slices.Clone(v.Prises), func(p prise) bool { return p.Faite })
	return m.a.RendreBloc("medicaments/liste", "accueil-medicaments", c, &v)
}

// echeances : « Racheter », quelques jours avant la fin de la boîte. Ce jour
// est passé et la boîte n'est pas rachetée (ou le stock était déjà bas) : à
// aujourd'hui. Pas pour les rappels du matin, qui demandent un seul jour :
// ils le diraient chaque matin.
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.MedicamentsFamille(ctx, f.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	auj := time.Now().In(debut.Location())
	prises, err := m.a.Q.PrisesEtStock(ctx, donnees.PrisesEtStockParams{FamilleID: f.ID, Aujourdhui: repetition.CleJour(auj)})
	if err != nil {
		return nil, err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, x := range l {
		dernier, ok := finPrevue(x, auj, prises)
		if !ok {
			continue
		}
		cle := repetition.CleJour(dernier.AddDate(0, 0, -joursAvantFin+1))
		if aujourdhui := repetition.CleJour(auj); cle < aujourdhui && fin.After(debut.AddDate(0, 0, 1)) {
			cle = aujourdhui
		}
		if cle < du || cle >= au {
			continue
		}
		if j, err := time.ParseInLocation(formatJour, cle, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: "Racheter : " + x.Nom, Emoji: "💊", URL: "/medicaments", Module: mod, Parents: true})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherMedicaments(ctx, donnees.ChercherMedicamentsParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		d := x.Prenom
		if x.Dose != "" {
			d += " · " + x.Dose
		}
		out = append(out, appli.Resultat{Emoji: "💊", Titre: x.Nom, Detail: d, URL: "/medicaments/" + strconv.FormatInt(x.ID, 10)})
	}
	return out, nil
}
