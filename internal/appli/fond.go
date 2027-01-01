// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"familycocon/internal/base"
	"familycocon/internal/distant"
)

// Demarrer lance les tâches de fond : ménage des sessions, invitations et
// appareils périmés (toutes les heures).
func (a *App) Demarrer(ctx context.Context) {
	a.EffacerProvisoires()
	// Avant le premier ménage : après une restauration, les fichiers que
	// la base cite à nouveau sont remis avant qu'on cherche les orphelins.
	a.RemettrePieces(ctx)
	if err := a.DemarrerPush(ctx); err != nil {
		a.Journal.Error("notifications push indisponibles", "erreur", err)
	}
	go a.rappelsQuotidiens(ctx)
	go a.chaqueMinute(ctx)
	if a.Config.SauvegardeA != "" {
		go a.sauvegardesAuto(ctx)
	}
	go func() {
		minuteur := time.NewTicker(time.Hour)
		defer minuteur.Stop()
		for {
			a.Menage(ctx)
			select {
			case <-ctx.Done():
				return
			case <-minuteur.C:
			}
		}
	}()
}

// rattraper : à appeler avec defer dans une tâche de fond. Une panique y est
// écrite au journal au lieu d'arrêter tout le serveur (les requêtes HTTP ont
// la même protection dans Envelopper).
func (a *App) rattraper(tache string) {
	if v := recover(); v != nil {
		a.Journal.Error("panique dans une tâche de fond", "tache", tache, "erreur", v, "pile", string(debug.Stack()))
	}
}

// Menage supprime ce qui a expiré.
func (a *App) Menage(ctx context.Context) {
	defer a.rattraper("ménage")
	t := time.Now()
	s, err1 := a.Q.PurgerSessions(ctx, t.Unix())
	i, err2 := a.Q.PurgerInvitations(ctx, t.Unix())
	// Appareil de confiance oublié après 400 jours sans visite.
	ap, err3 := a.Q.PurgerAppareils(ctx, t.Add(-400*24*time.Hour).Unix())
	// Nouvelles de la famille de plus de 7 jours (aussi celles d'une
	// famille qui n'en écrit plus).
	nv, err4 := a.Q.PurgerJournal(ctx, t.Unix()-joursActivite*24*3600)
	for _, err := range []error{err1, err2, err3, err4} {
		if err != nil && ctx.Err() == nil {
			a.Journal.Error("ménage", "erreur", err)
		}
	}
	if s+i+ap+nv > 0 {
		a.Journal.Debug("ménage", "sessions", s, "invitations", i, "appareils", ap, "nouvelles", nv)
	}
	a.ViderCorbeillePerimee(ctx, t)
	a.commencerUsages(ctx, t)
	// Absences finies depuis plus d'un an.
	if err := a.Q.SupprimerAbsencesFinies(ctx, t.AddDate(-1, 0, 0).Format("2006-01-02")); err != nil {
		a.Journal.Warn("ménage des absences", "erreur", err)
	}
	a.EffacerFichiersOrphelins(ctx, t)
}

// fichiersCites : les fichiers du dossier pieces que la base cite, en
// chemins relatifs « famille/nom ».
func (a *App) fichiersCites(ctx context.Context) (map[string]bool, error) {
	l, err := a.Q.FichiersConnus(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(l))
	for _, f := range l {
		out[filepath.Join(strconv.FormatInt(f.FamilleID, 10), filepath.Base(f.Fichier))] = true
	}
	return out, nil
}

// RemettrePieces : les fichiers cités par la base mais absents du dossier
// pieces (base restaurée d'une sauvegarde, pièce supprimée depuis) sont
// recopiés depuis la sauvegarde : sauvegardes/pieces, sinon
// sauvegardes/pieces-effacees (le jour le plus récent d'abord). Appelée au
// démarrage (une restauration se fait serveur arrêté).
func (a *App) RemettrePieces(ctx context.Context) {
	defer a.rattraper("remise des fichiers")
	cites, err := a.fichiersCites(ctx)
	if err != nil {
		a.Journal.Error("remise des fichiers : liste", "erreur", err)
		return
	}
	sauvegardes := filepath.Join(a.Config.Donnees, "sauvegardes")
	sources := []string{filepath.Join(sauvegardes, "pieces")}
	if jours, err := os.ReadDir(filepath.Join(sauvegardes, "pieces-effacees")); err == nil {
		for i := len(jours) - 1; i >= 0; i-- { // ReadDir trie par nom : AAAA-MM-JJ
			if jours[i].IsDir() {
				sources = append(sources, filepath.Join(sauvegardes, "pieces-effacees", jours[i].Name()))
			}
		}
	}
	remis, perdus := 0, 0
	for rel := range cites {
		cible := filepath.Join(a.DossierPieces(), rel)
		if _, err := os.Stat(cible); !errors.Is(err, fs.ErrNotExist) {
			continue // présent (ou erreur du disque : rien à faire ici)
		}
		ok := false
		for _, src := range sources {
			if _, err := os.Stat(filepath.Join(src, rel)); err != nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(cible), 0o750); err == nil && copierUn(filepath.Join(src, rel), cible) == nil {
				ok = true
				break
			}
		}
		if ok {
			remis++
		} else {
			perdus++
		}
	}
	if remis > 0 {
		a.Journal.Info("fichiers remis depuis la sauvegarde", "nombre", remis)
	}
	if perdus > 0 {
		a.Journal.Warn("fichiers cités par la base introuvables, même dans la sauvegarde", "nombre", perdus)
	}
}

// orphelinApres : un fichier que la base ne cite pas est effacé s'il a plus
// de 24 h. Un fichier tout juste écrit attend encore sa ligne dans la base
// (envoi en cours, reprise Fuelio dans une longue transaction).
const orphelinApres = 24 * time.Hour

// EffacerFichiersOrphelins : les fichiers du dossier pieces que la base ne
// cite plus (base restaurée d'une sauvegarde plus ancienne, arrêt brutal
// entre l'écriture du fichier et celle de la ligne) et vieux de plus de
// 24 h sont effacés. Une copie reste dans la sauvegarde (rangée dans
// pieces-effacees à la sauvegarde suivante) ; s'il n'y en a pas (sauvegarde
// automatique coupée), le fichier est rangé dans pieces-effacees d'abord : une
// base restaurée par erreur ne fait pas perdre les photos récentes.
func (a *App) EffacerFichiersOrphelins(ctx context.Context, maintenant time.Time) {
	defer a.rattraper("ménage des fichiers")
	cites, err := a.fichiersCites(ctx)
	if err != nil {
		if ctx.Err() == nil {
			a.Journal.Error("ménage des fichiers : liste", "erreur", err)
		}
		return
	}
	limite := maintenant.Add(-orphelinApres)
	familles, err := os.ReadDir(a.DossierPieces())
	if err != nil {
		return // pas encore de dossier
	}
	sauvegardes := filepath.Join(a.Config.Donnees, "sauvegardes")
	n := 0
	for _, fam := range familles {
		if _, err := strconv.ParseInt(fam.Name(), 10, 64); err != nil || !fam.IsDir() {
			continue // seulement pieces/<famille>/
		}
		fichiers, err := os.ReadDir(filepath.Join(a.DossierPieces(), fam.Name()))
		if err != nil {
			continue
		}
		for _, f := range fichiers {
			rel := filepath.Join(fam.Name(), f.Name())
			if !f.Type().IsRegular() || strings.HasSuffix(f.Name(), ".tmp") || cites[rel] {
				continue
			}
			info, err := f.Info()
			if err != nil || info.ModTime().After(limite) {
				continue
			}
			if err := garderCopie(filepath.Join(a.DossierPieces(), rel), sauvegardes, rel, maintenant); err != nil {
				a.Journal.Warn("fichier orphelin gardé : pas de copie possible", "fichier", rel, "erreur", err)
				continue
			}
			if err := os.Remove(filepath.Join(a.DossierPieces(), rel)); err != nil {
				a.Journal.Warn("fichier orphelin non effacé", "fichier", rel, "erreur", err)
				continue
			}
			n++
		}
	}
	if n > 0 {
		a.Journal.Info("fichiers que la base ne cite plus effacés", "nombre", n)
	}
	// Le ménage de la sauvegarde ne passe pas si elle est coupée.
	if err := viderEffaces(filepath.Join(sauvegardes, "pieces-effacees"), a.Config.SauvegardeNb, maintenant); err != nil {
		a.Journal.Warn("ménage des photos sauvegardées raté", "erreur", err)
	}
}

// garderCopie : le fichier src est copié dans pieces-effacees/<jour>, sauf
// s'il est déjà dans la sauvegarde.
func garderCopie(src, sauvegardes, rel string, maintenant time.Time) error {
	if _, err := os.Stat(filepath.Join(sauvegardes, "pieces", rel)); err == nil {
		return nil
	}
	cible := filepath.Join(sauvegardes, "pieces-effacees", maintenant.Format("2006-01-02"), rel)
	if err := os.MkdirAll(filepath.Dir(cible), 0o750); err != nil {
		return err
	}
	return copierUn(src, cible)
}

// Arreter ferme proprement ce qui doit l'être avant l'arrêt du serveur.
func (a *App) Arreter() { a.Direct.fermer() }

// prochaine : la prochaine heure « HH:MM » (heure du serveur, variable TZ).
func prochaine(maintenant time.Time, hhmm string) time.Time {
	h, _ := time.Parse("15:04", hhmm)
	t := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), h.Hour(), h.Minute(), 0, 0, maintenant.Location())
	if !t.After(maintenant) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// sauvegardesAuto : une sauvegarde vérifiée chaque jour à FC_SAUVEGARDE_HEURE,
// dans FC_DONNEES/sauvegardes ; seules les FC_SAUVEGARDE_GARDER dernières
// sont gardées.
func (a *App) sauvegardesAuto(ctx context.Context) {
	dossier := filepath.Join(a.Config.Donnees, "sauvegardes")
	for quand := a.premiereSauvegarde(ctx, time.Now()); ; quand = prochaine(time.Now(), a.Config.SauvegardeA) {
		a.Journal.Debug("prochaine sauvegarde automatique", "dans", time.Until(quand).Round(time.Minute).String())
		// Par morceaux : une machine mise en veille n'avance pas son minuteur.
		for reste := time.Until(quand); reste > 0; reste = time.Until(quand) {
			minuteur := time.NewTimer(min(reste, 5*time.Minute))
			select {
			case <-ctx.Done():
				minuteur.Stop()
				return
			case <-minuteur.C:
			}
		}
		a.sauvegarder(ctx, dossier)
	}
}

// premiereSauvegarde : après un démarrage, à l'heure réglée. Celle d'avant n'a pas eu lieu (serveur
// éteint à cette heure) : dans deux minutes, le temps que tout démarre.
func (a *App) premiereSauvegarde(ctx context.Context, maintenant time.Time) time.Time {
	quand := prochaine(maintenant, a.Config.SauvegardeA)
	if e, ok := a.DerniereSauvegarde(ctx); ok && e.Le >= quand.AddDate(0, 0, -1).Unix() {
		return quand
	}
	if l, err := a.Q.ToutesFamilles(ctx); err != nil || len(l) == 0 {
		return quand // serveur tout neuf : rien à garder
	}
	if bientot := maintenant.Add(2 * time.Minute); bientot.Before(quand) {
		return bientot
	}
	return quand
}

// sauvegarder : la sauvegarde du jour (base, photos, copie distante), puis
// l'essai de restauration de la semaine.
func (a *App) sauvegarder(ctx context.Context, dossier string) {
	defer a.rattraper("sauvegarde automatique")
	debut := time.Now()
	chemin, err := base.SauvegardeAuto(ctx, a.DB, dossier, a.Config.SauvegardeNb)
	if err != nil {
		a.Journal.Error("sauvegarde automatique ratée", "erreur", err)
		// Montrée aux parents et à la supervision (sans le chemin).
		a.noterSauvegarde(ctx, EtatSauvegarde{Le: time.Now().Unix(), Erreur: "la sauvegarde a échoué : voir le journal du serveur"})
		a.prevenirParents(ctx, "⚠️ La dernière sauvegarde a échoué")
		return
	}
	etat := EtatSauvegarde{Le: time.Now().Unix(), OK: true}
	if fi, err := os.Stat(chemin); err == nil {
		etat.Taille = fi.Size()
	}
	// Copie chiffrée hors de la maison (stockage S3), si réglée.
	nomDistant := ""
	if a.Config.S3 != nil {
		avant, _ := a.DerniereSauvegarde(ctx)
		etat.Distant, nomDistant = a.envoyerDistant(ctx, chemin, dossier)
		if nomDistant == "" {
			etat.DistantRates = avant.DistantRates + 1
			// Pas au premier : une coupure d'internet se répare seule. Puis une
			// fois par semaine tant que ça dure.
			if etat.DistantRates%7 == ratesAvantAlerte {
				a.prevenirParents(ctx, fmt.Sprintf("⚠️ Copie hors de la maison ratée %d fois de suite : voir Ma famille", etat.DistantRates))
			}
		}
	}
	// Les photos jointes (tickets) sont des fichiers à côté de la base :
	// les nouvelles sont copiées dans sauvegardes/pieces.
	if n, err := CopierNouveaux(a.DossierPieces(), filepath.Join(dossier, "pieces")); err != nil {
		a.Journal.Error("sauvegarde des photos ratée", "erreur", err)
		etat.OK, etat.Erreur = false, "la base est sauvegardée, mais pas toutes les photos et documents : voir le journal du serveur"
		a.prevenirParents(ctx, "⚠️ Des photos ou documents n'ont pas été sauvegardés")
	} else if n > 0 {
		a.Journal.Info("photos sauvegardées", "nouvelles", n)
	}
	a.noterSauvegarde(ctx, etat)
	// Celles effacées de l'appli quittent la sauvegarde, gardées encore
	// autant de jours que les copies de la base qui peuvent les citer.
	if n, err := RangerEffaces(a.DossierPieces(), filepath.Join(dossier, "pieces"), filepath.Join(dossier, "pieces-effacees"),
		a.Config.SauvegardeNb, time.Now()); err != nil {
		a.Journal.Error("ménage des photos sauvegardées raté", "erreur", err)
	} else if n > 0 {
		a.Journal.Info("photos effacées rangées à part dans la sauvegarde", "nombre", n)
	}
	a.Journal.Info("sauvegarde automatique faite", "fichier", chemin, "duree_ms", time.Since(debut).Milliseconds())
	a.essayerSiBesoin(ctx, dossier, chemin, nomDistant)
}

// ratesAvantAlerte : copies distantes ratées de suite avant d'avertir.
const ratesAvantAlerte = 3

// envoyerDistant : copie la sauvegarde de la base vers le stockage S3.
// Renvoie « ok » ou un message court (montré aux parents, sans secret), et le
// nom du fichier déposé.
// Les photos jointes ne partent pas : trop lourdes chaque nuit (voir SPEC).
func (a *App) envoyerDistant(ctx context.Context, chemin, dossier string) (etat, nom string) {
	debut := time.Now()
	nom, err := distant.Envoyer(ctx, a.Config.S3, a.Config.CleSauvegarde, chemin, filepath.Join(dossier, "envoi"), nil)
	if err != nil {
		a.Journal.Error("copie distante de la sauvegarde ratée", "seau", a.Config.S3.Seau, "erreur", err)
		return "copie hors de la maison ratée : " + err.Error(), ""
	}
	a.Journal.Info("sauvegarde copiée hors de la maison", "seau", a.Config.S3.Seau, "fichier", nom,
		"duree_ms", time.Since(debut).Milliseconds())
	return "ok", nom
}

// RangerEffaces : les fichiers de la sauvegarde dst qui n'existent plus
// dans src (pièce supprimée, membre retiré) sont déplacés dans
// corbeille/AAAA-MM-JJ (le jour où on l'a vu), puis les dossiers trop vieux
// sont effacés (viderEffaces). Renvoie le nombre de fichiers rangés.
func RangerEffaces(src, dst, corbeille string, garder int, maintenant time.Time) (int, error) {
	jour := maintenant.Format("2006-01-02")
	n := 0
	err := filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dst {
			return fs.SkipAll
		}
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".tmp") {
			return err
		}
		rel, err := filepath.Rel(dst, p)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(src, rel)); !errors.Is(err, fs.ErrNotExist) {
			return err // encore là (ou erreur à remonter)
		}
		cible := filepath.Join(corbeille, jour, rel)
		if err := os.MkdirAll(filepath.Dir(cible), 0o750); err != nil {
			return err
		}
		n++
		return os.Rename(p, cible)
	})
	if err != nil {
		return n, err
	}
	return n, viderEffaces(corbeille, garder, maintenant)
}

// viderEffaces : les dossiers de la corbeille plus vieux que « garder » jours
// et que la plus vieille copie automatique de la base sont effacés. Une base
// gardée retrouve donc toujours ses fichiers (les copies sont gardées par
// nombre : serveur éteint deux semaines, elles sont plus vieilles), et la
// sauvegarde ne grossit pas sans fin.
func viderEffaces(corbeille string, garder int, maintenant time.Time) error {
	jours, err := os.ReadDir(corbeille)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	limite := maintenant.AddDate(0, 0, -max(garder, 1)).Format("2006-01-02")
	bases, _ := filepath.Glob(filepath.Join(filepath.Dir(corbeille), "auto-*.db"))
	for _, b := range bases {
		// auto-AAAAMMJJ-HHMMSS.db
		if j, err := time.Parse("20060102", strings.SplitN(strings.TrimPrefix(filepath.Base(b), "auto-"), "-", 2)[0]); err == nil {
			limite = min(limite, j.Format("2006-01-02"))
		}
	}
	for _, j := range jours {
		if j.IsDir() && len(j.Name()) == 10 && j.Name() < limite {
			if err := os.RemoveAll(filepath.Join(corbeille, j.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// EffacerProvisoires : les fichiers provisoires laissés par un arrêt
// brutal (reprise Fuelio : jusqu'à 3 Gio ; pièce jointe ou photo coupée).
// Appelée au démarrage seulement : le verrou du dossier des données est
// pris, aucun envoi n'est en cours.
func (a *App) EffacerProvisoires() {
	var l []string
	for _, motif := range []string{
		filepath.Join(a.Config.Donnees, "fuelio-*.tmp"),
		filepath.Join(a.DossierPieces(), "*", "*.tmp"),
		// Copie hors de la maison coupée pendant l'envoi (voir internal/distant).
		filepath.Join(a.Config.Donnees, "sauvegardes", "envoi", "envoi-*.tmp"),
		// Copies entières de la base, coupées avant la fin.
		filepath.Join(a.Config.Donnees, "sauvegardes", "auto-*.db.partiel"),
		filepath.Join(a.Config.Donnees, base.NomFichier+".restauration"),
	} {
		m, _ := filepath.Glob(motif)
		l = append(l, m...)
	}
	// « -sauvegarde - » peut tourner en ce moment (docker exec) : seulement
	// les vieilles.
	m, _ := filepath.Glob(filepath.Join(a.Config.Donnees, "sauvegardes", ".flux-*.db"))
	for _, f := range m {
		if fi, err := os.Stat(f); err == nil && time.Since(fi.ModTime()) > time.Hour {
			l = append(l, f)
		}
	}
	// Essai de restauration coupé : une copie de la base, à ne pas laisser.
	if err := os.RemoveAll(filepath.Join(a.Config.Donnees, "sauvegardes", "essai")); err != nil {
		a.Journal.Warn("essai de restauration non effacé", "erreur", err)
	}
	// Reprise de Tududi coupée : un dossier (la sauvegarde et ses fichiers).
	m, _ = filepath.Glob(filepath.Join(a.Config.Donnees, "tududi-*.tmp"))
	for _, d := range m {
		if err := os.RemoveAll(d); err != nil {
			a.Journal.Warn("dossier provisoire non effacé", "dossier", d, "erreur", err)
		}
	}
	for _, f := range l {
		if err := os.Remove(f); err != nil {
			a.Journal.Warn("fichier provisoire non effacé", "fichier", f, "erreur", err)
		}
	}
	if len(l) > 0 {
		a.Journal.Info("fichiers provisoires effacés", "nombre", len(l))
	}
}

// CopierNouveaux : copie de src vers dst les fichiers qui n'y sont pas
// encore (les photos ne changent jamais une fois écrites). Un fichier
// illisible n'empêche pas de copier les suivants ; l'erreur est renvoyée à la
// fin. Renvoie le nombre de fichiers copiés. src absent : rien à faire.
func CopierNouveaux(src, dst string) (int, error) {
	n, rates := 0, 0
	var premiere error
	rate := func(err error) error {
		// Effacé de l'appli pendant la copie : ce n'est pas une erreur.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if rates++; premiere == nil {
			premiere = err
		}
		// Sauvegarde pleine ou en lecture seule : inutile d'insister.
		if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.EDQUOT) {
			return fs.SkipAll
		}
		return nil
	}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == src {
			return fs.SkipAll
		}
		if err != nil {
			return rate(err)
		}
		if d.IsDir() || strings.HasSuffix(p, ".tmp") {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		cible := filepath.Join(dst, rel)
		if _, err := os.Stat(cible); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(cible), 0o750); err != nil {
			return rate(err)
		}
		if err := copierUn(p, cible); err != nil {
			return rate(err)
		}
		n++
		return nil
	})
	if err == nil && rates > 0 {
		err = fmt.Errorf("%d fichiers non copiés, dont : %w", rates, premiere)
	}
	return n, err
}

// copierUn : copie un fichier, écrit sous un nom provisoire (.tmp) puis
// renommé : jamais de fichier coupé à sa place.
func copierUn(src, cible string) error {
	entree, err := os.Open(src)
	if err != nil {
		return err
	}
	defer entree.Close()
	sortie, err := os.OpenFile(cible+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(sortie, entree); err != nil {
		sortie.Close()
		_ = os.Remove(cible + ".tmp")
		return err
	}
	if err := sortie.Close(); err != nil {
		_ = os.Remove(cible + ".tmp")
		return err
	}
	return os.Rename(cible+".tmp", cible)
}

// DossierPieces : le dossier des photos gardées (tickets du carnet, photos
// des notes), à côté de la base : pieces/<famille>/<nom>.jpg.
func (a *App) DossierPieces() string { return filepath.Join(a.Config.Donnees, "pieces") }

// MinuteFunc : une tâche lancée chaque minute (rappels à une heure dite…).
type MinuteFunc func(ctx context.Context, maintenant time.Time)

// AjouterMinute : une tâche de plus, lancée chaque minute (au démarrage
// aussi : un rappel tombé pendant un arrêt part à la reprise).
func (a *App) AjouterMinute(f MinuteFunc) { a.minutes = append(a.minutes, f) }

// AjouterJour : une tâche de ménage, une fois par jour : à 3 h, ou plus tard
// si le serveur était éteint à cette heure (NAS arrêté la nuit). Repasser deux
// fois le même jour (redémarrage) ne doit rien changer.
func (a *App) AjouterJour(f MinuteFunc) { a.jours = append(a.jours, f) }

// heureMenage : les tâches de chaque jour partent à partir de cette heure.
const heureMenage = 3

func (a *App) chaqueMinute(ctx context.Context) {
	minuteur := time.NewTicker(time.Minute)
	defer minuteur.Stop()
	for {
		a.TachesMinute(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-minuteur.C:
		}
	}
}

// TachesMinute : lance les tâches de chaque minute (appelée aussi par les tests).
func (a *App) TachesMinute(ctx context.Context, maintenant time.Time) {
	fs := a.minutes
	if jour := maintenant.Format("2006-01-02"); maintenant.Hour() >= heureMenage && jour != a.jourMenage {
		a.jourMenage = jour
		fs = slices.Concat(a.minutes, a.jours) // les rappels d'abord
	}
	for _, f := range fs {
		func() {
			defer a.rattraper("tâche de chaque minute")
			f(ctx, maintenant)
		}()
	}
}
