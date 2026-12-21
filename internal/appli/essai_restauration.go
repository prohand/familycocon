// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"familycocon/internal/base"
	"familycocon/internal/config"
	"familycocon/internal/distant"
	"familycocon/internal/donnees"
)

// Essai de restauration : une sauvegarde qu'on n'a jamais restaurée n'est
// pas sûre. Une fois par semaine, après la sauvegarde de la nuit, elle est
// restaurée pour de vrai dans un dossier à part (sauvegardes/essai), ouverte
// et vérifiée, puis effacée. Si une copie part vers un stockage S3, elle est
// aussi retéléchargée et déchiffrée : la clé FC_SAUVEGARDE_CLE marche.
// Un échec est montré aux parents (Ma famille → Serveur) et notifié le matin.

const (
	cleEssai     = "essai-restauration" // ligne de la table serveur
	essaiTousLes = 7 * 24 * time.Hour
)

// etatEssai : le dernier essai.
type etatEssai struct {
	Le     int64  `json:"le"`
	OK     bool   `json:"ok"`
	Erreur string `json:"erreur,omitempty"` // message court, sans chemin
}

func (a *App) dernierEssai(ctx context.Context) (etatEssai, bool) {
	var e etatEssai
	b, err := a.Q.LireServeur(ctx, cleEssai)
	if err != nil || json.Unmarshal(b, &e) != nil {
		return e, false
	}
	return e, true
}

// essayerSiBesoin : l'essai de la semaine (de la nuit suivante si le dernier
// a échoué). chemin : la sauvegarde qui vient d'être faite ; nomDistant : sa
// copie S3 (vide : aucune).
func (a *App) essayerSiBesoin(ctx context.Context, dossier, chemin, nomDistant string) {
	// Une heure de marge : la sauvegarde ne part pas à la seconde près.
	if e, ok := a.dernierEssai(ctx); ok && e.OK && time.Since(time.Unix(e.Le, 0)) < essaiTousLes-time.Hour {
		return
	}
	if l, err := a.Q.ToutesFamilles(ctx); err != nil || len(l) == 0 {
		return // serveur tout neuf : rien à vérifier
	}
	debut := time.Now()
	e := etatEssai{Le: debut.Unix(), OK: true}
	if err := a.essayer(ctx, filepath.Join(dossier, "essai"), chemin, nomDistant); err != nil {
		if ctx.Err() != nil { // arrêt du serveur pendant l'essai
			return
		}
		e.OK, e.Erreur = false, err.Error()
		a.prevenirParents(ctx, "⚠️ La sauvegarde n'a pas pu être relue : voir Ma famille")
	} else {
		a.Journal.Info("essai de restauration réussi", "duree_ms", time.Since(debut).Milliseconds())
	}
	b, _ := json.Marshal(e)
	if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleEssai, Valeur: b}); err != nil {
		a.Journal.Warn("essai de restauration : résultat non noté", "erreur", err)
	}
}

// essayer : l'erreur rendue est courte et sans chemin (le détail va au
// journal).
func (a *App) essayer(ctx context.Context, essai, chemin, nomDistant string) error {
	_ = os.RemoveAll(essai) // reste d'un essai coupé
	defer os.RemoveAll(essai)
	if err := base.EssayerRestauration(ctx, chemin, filepath.Join(essai, "ici")); err != nil {
		a.Journal.Error("essai de restauration raté", "erreur", err)
		return errors.New("la dernière sauvegarde ne se restaure pas : voir le journal du serveur")
	}
	if nomDistant == "" {
		return nil
	}
	if err := os.MkdirAll(essai, 0o700); err != nil {
		return errors.New("essai impossible : dossier des sauvegardes")
	}
	copie := filepath.Join(essai, "distante.db")
	err := distant.Relire(ctx, a.Config.S3, a.Config.CleSauvegarde, nomDistant, copie, essai, a.tailleBase(ctx)+64<<20)
	if errors.Is(err, distant.ErrLectureInterdite) {
		a.Journal.Info("essai de restauration : la clé S3 ne permet pas de relire, copie distante non vérifiée")
		return nil
	}
	if err == nil {
		err = base.EssayerRestauration(ctx, copie, filepath.Join(essai, "distante"))
	}
	if err != nil {
		a.Journal.Error("essai de restauration de la copie distante raté", "erreur", err)
		return errors.New("la copie hors de la maison ne se relit pas : voir le journal du serveur")
	}
	return nil
}

// cleAlerte : l'alerte à envoyer aux parents (ligne de la table serveur).
const cleAlerte = "alerte-sauvegarde"

// prevenirParents : retient une alerte pour les parents. Les sauvegardes se
// font la nuit : elle part le matin, à l'heure des rappels.
func (a *App) prevenirParents(ctx context.Context, texte string) {
	if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleAlerte, Valeur: []byte(texte)}); err != nil {
		a.Journal.Warn("sauvegarde : alerte non notée", "erreur", err)
	}
}

// envoyerAlerte : envoie l'alerte retenue, sur un serveur d'une seule famille
// (ailleurs, les sauvegardes regardent l'administrateur : journal). Appelée à
// chaque heure ; une seule fois par alerte.
func (a *App) envoyerAlerte(ctx context.Context, maintenant time.Time) {
	if a.Push == nil || a.Config.Inscriptions != config.InscriptionPremiere {
		return
	}
	texte, err := a.Q.LireServeur(ctx, cleAlerte)
	if err != nil || len(texte) == 0 {
		return // pas d'alerte
	}
	familles, err := a.Q.ToutesFamilles(ctx)
	if err != nil {
		a.Journal.Error("sauvegarde : familles", "erreur", err)
		return
	}
	for _, f := range familles {
		if h := maintenant.Add(time.Minute).In(lieuFamille(f)).Hour(); h < heureRappels || h >= finRattrapage {
			return
		}
		a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleRappels, texte: string(texte), url: "/famille", parents: true, toujours: true})
	}
	if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleAlerte, Valeur: []byte{}}); err != nil {
		a.Journal.Warn("sauvegarde : alerte non effacée", "erreur", err)
	}
}
