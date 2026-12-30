// SPDX-License-Identifier: GPL-3.0-or-later

// FamilyCocon : application web d'organisation familiale, auto-hébergée.
//
// Utilisation :
//
//	familycocon                       lance le serveur
//	familycocon -sante                vérifie que le serveur répond (HEALTHCHECK Docker)
//	familycocon -sauvegarde FICHIER   copie la base à chaud (VACUUM INTO)
//	familycocon -restaurer FICHIER    remet une sauvegarde en place (serveur ARRÊTÉ)
//	familycocon -dechiffrer FICHIER   rend lisible une copie envoyée hors de la maison
//	                                  (FC_SAUVEGARDE_CLE) : donne un .db pour -restaurer
//	familycocon -reinitialiser-mfa IDENTIFIANT
//	                                  retire la double authentification et les passkeys
//	                                  d'un compte bloqué (serveur lancé ou non)
//	familycocon -nouveau-mot-de-passe IDENTIFIANT
//	                                  mot de passe oublié : en donne un nouveau, au hasard
//	                                  (serveur lancé ou non)
//	familycocon -version              affiche la version
//
// La configuration est lue dans les variables d'environnement (voir .env.exemple).
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // fuseaux horaires embarqués : l'image « scratch » n'en a pas

	"familycocon/internal/appli"
	"familycocon/internal/base"
	"familycocon/internal/config"
	"familycocon/internal/distant"
	"familycocon/internal/donnees"
	"familycocon/internal/version"
)

func main() {
	sante := flag.Bool("sante", false, "vérifie que le serveur répond (code de sortie 0 = ok)")
	sauvegarde := flag.String("sauvegarde", "", "copie la base dans ce fichier (un nom seul : dans FC_DONNEES/sauvegardes)")
	restaurer := flag.String("restaurer", "", "remet cette sauvegarde en place (le serveur doit être arrêté)")
	afficherVersion := flag.Bool("version", false, "affiche la version")
	dechiffrer := flag.String("dechiffrer", "", "déchiffre une copie distante (.db.gz.fcsav) avec FC_SAUVEGARDE_CLE")
	reinitialiser := flag.String("reinitialiser-mfa", "", "retire la double authentification et les passkeys de ce compte (identifiant de connexion)")
	motDePasse := flag.String("nouveau-mot-de-passe", "", "donne un nouveau mot de passe, au hasard, à ce compte (identifiant de connexion)")
	flag.Parse()
	if *dechiffrer != "" {
		// Sans le reste de la configuration : on peut être sur une machine neuve.
		os.Exit(dechiffrerCopie(*dechiffrer))
	}

	if *afficherVersion {
		fmt.Println("familycocon", version.Version, version.Commit)
		return
	}
	cfg, err := config.Lire()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration :", err)
		os.Exit(2)
	}
	switch {
	case *sante:
		os.Exit(verifierSante(cfg))
	case *restaurer != "":
		ancienne, err := base.Restaurer(context.Background(), *restaurer, cfg.Donnees)
		if err != nil {
			fmt.Fprintln(os.Stderr, "restauration :", err)
			os.Exit(1)
		}
		fmt.Println("base restaurée depuis", *restaurer)
		if ancienne != "" {
			fmt.Println("ancienne base gardée :", ancienne)
		}
		// Les fichiers (photos, pièces jointes) ne sont pas dans la base :
		// ceux qui manquent sont remis depuis la sauvegarde au démarrage.
		fmt.Println("fichiers des pièces : remis depuis sauvegardes/ au prochain démarrage")
		return
	case *reinitialiser != "":
		if err := reinitialiserMFA(cfg, *reinitialiser); err != nil {
			fmt.Fprintln(os.Stderr, "réinitialisation :", err)
			os.Exit(1)
		}
		return
	case *motDePasse != "":
		mdp, err := nouveauMotDePasse(cfg, *motDePasse)
		if err != nil {
			fmt.Fprintln(os.Stderr, "mot de passe :", err)
			os.Exit(1)
		}
		fmt.Println("nouveau mot de passe :", mdp)
		fmt.Println("à changer ensuite dans l'appli, page Moi. Le membre est déconnecté partout ; ses notifications sont à réactiver.")
		fmt.Println("« Trop d'essais » à la connexion : attendez, ou relancez le serveur.")
		return
	case *sauvegarde != "":
		if err := sauvegarder(cfg, *sauvegarde); err != nil {
			fmt.Fprintln(os.Stderr, "sauvegarde :", err)
			os.Exit(1)
		}
		return
	}
	if err := servir(cfg); err != nil {
		slog.Error("arrêt sur erreur", "erreur", err)
		os.Exit(1)
	}
}

func nouveauJournal(cfg *config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.NiveauLogs}
	if cfg.FormatLogs == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

func ouvrirBase(cfg *config.Config) (*sql.DB, error) {
	return base.Ouvrir(filepath.Join(cfg.Donnees, base.NomFichier))
}

func servir(cfg *config.Config) error {
	journal := nouveauJournal(cfg)
	slog.SetDefault(journal)
	journal.Info("démarrage de FamilyCocon", "version", version.Version, "adresse", cfg.Adresse,
		"url", cfg.URLPublique.String(), "donnees", cfg.Donnees)
	// La copie hors de la maison suit la sauvegarde automatique : sans elle,
	// rien ne part jamais vers le stockage S3.
	if cfg.S3 != nil && cfg.SauvegardeA == "" {
		journal.Warn("FC_S3_SEAU est réglé mais FC_SAUVEGARDE_HEURE=non : aucune copie ne sera envoyée")
	}

	// Un seul serveur par dossier de données ; la restauration prend le même
	// verrou et refuse donc de remplacer la base d'un serveur en marche.
	liberer, err := base.Verrouiller(cfg.Donnees)
	if err != nil {
		return err
	}
	defer liberer()
	db, err := ouvrirBase(cfg)
	if err != nil {
		return fmt.Errorf("ouverture de la base : %w", err)
	}
	defer db.Close()
	ctx, arreter := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer arreter()

	copie, err := base.Migrer(ctx, db, filepath.Join(cfg.Donnees, "sauvegardes"))
	if err != nil {
		return err
	}
	if copie != "" {
		journal.Info("base mise à jour ; copie d'avant la mise à jour gardée", "copie", copie)
	}

	a, err := appli.Nouvelle(cfg, db, journal)
	if err != nil {
		return err
	}
	if err := brancherModules(a); err != nil {
		return err
	}
	if err := a.ChargerGabarits(); err != nil {
		return fmt.Errorf("gabarits : %w", err)
	}
	a.Demarrer(ctx) // tâches de fond (ménage des sessions, sauvegardes…)

	srv := &http.Server{
		Addr:              cfg.Adresse,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second, // levé pour le flux temps réel (SSE)
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(journal.Handler(), slog.LevelWarn),
	}
	erreurs := make(chan error, 1)
	go func() { erreurs <- srv.ListenAndServe() }()
	journal.Info("serveur prêt", "adresse", cfg.Adresse)

	select {
	case err := <-erreurs:
		return err
	case <-ctx.Done():
	}
	journal.Info("arrêt demandé")
	a.Arreter() // ferme les flux temps réel pour que Shutdown n'attende pas
	fin, annuler := context.WithTimeout(context.Background(), 10*time.Second)
	defer annuler()
	if err := srv.Shutdown(fin); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	journal.Info("arrêt terminé")
	return nil
}

// verifierSante interroge /health sur la machine même (HEALTHCHECK Docker :
// l'image n'a ni curl ni wget).
func verifierSante(cfg *config.Config) int {
	hote, port, err := net.SplitHostPort(cfg.Adresse)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if hote == "" || hote == "0.0.0.0" || hote == "::" {
		hote = "127.0.0.1"
	}
	client := &http.Client{Timeout: 4 * time.Second}
	rep, err := client.Get("http://" + net.JoinHostPort(hote, port) + "/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, "santé :", err)
		return 1
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "santé : statut", rep.StatusCode)
		return 1
	}
	return 0
}

// sauvegarder copie la base à chaud, puis vérifie la copie. Cible « - » :
// la copie est écrite sur la sortie standard (docker exec … > fichier.db).
func sauvegarder(cfg *config.Config, cible string) error {
	// Ouvrir créerait une base vide au mauvais endroit, copiée sans rien dire.
	if _, err := os.Stat(filepath.Join(cfg.Donnees, base.NomFichier)); err != nil {
		return err
	}
	flux := cible == "-"
	if flux {
		cible = filepath.Join(cfg.Donnees, "sauvegardes", fmt.Sprintf(".flux-%d.db", time.Now().UnixNano()))
	} else if !strings.ContainsRune(cible, '/') {
		cible = filepath.Join(cfg.Donnees, "sauvegardes", cible)
	}
	if err := os.MkdirAll(filepath.Dir(cible), 0o700); err != nil {
		return err
	}
	db, err := ouvrirBase(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, annuler := context.WithTimeout(context.Background(), 5*time.Minute)
	defer annuler()
	if _, err := base.CopierVers(ctx, db, cible); err != nil {
		return err
	}
	if flux {
		defer os.Remove(cible)
	}
	copie, err := base.OuvrirLecture(cible)
	if err != nil {
		return err
	}
	err = base.Verifier(ctx, copie)
	copie.Close()
	if err != nil {
		return err
	}
	if flux {
		f, err := os.Open(cible)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(os.Stdout, f)
		return err
	}
	fmt.Println("sauvegarde faite :", cible)
	return nil
}

// reinitialiserMFA : un compte bloqué (téléphone perdu, passkeys d'une
// ancienne adresse) et pas d'autre parent pour le débloquer. Comme le bouton
// de la page Ma famille. Peut tourner serveur lancé : SQLite attend son tour
// (WAL), et le serveur relit les sessions en base à chaque page.
func reinitialiserMFA(cfg *config.Config, identifiant string) error {
	m, err := modifierCompte(cfg, identifiant, func(ctx context.Context, q *donnees.Queries, m donnees.Membre) error {
		return appli.ReinitialiserSecurite(ctx, q, m.ID)
	})
	if err != nil {
		return err
	}
	fmt.Printf("double authentification et passkeys de « %s » retirées, sessions fermées.\n", m.Identifiant.String)
	fmt.Println("la connexion se fait avec le mot de passe : remettez ensuite un second facteur (page Moi), les notifications et le lien de l'agenda.")
	return nil
}

// nouveauMotDePasse : mot de passe oublié. Tiré au hasard (80 bits), et pas
// demandé en argument : il resterait dans l'historique du terminal. Le second
// facteur ne change pas.
func nouveauMotDePasse(cfg *config.Config, identifiant string) (string, error) {
	h := strings.ToLower(rand.Text()) // lettres et chiffres de 2 à 7 : ni 0, ni 1
	mdp := strings.Join([]string{h[:4], h[4:8], h[8:12], h[12:16]}, "-")
	_, err := modifierCompte(cfg, identifiant, func(ctx context.Context, q *donnees.Queries, m donnees.Membre) error {
		if !m.Mdp.Valid {
			return errors.New("ce compte n'a pas de mot de passe (code PIN : un parent le change dans Ma famille)")
		}
		empreinte, err := appli.Empreinte(mdp)
		if err != nil {
			return err
		}
		if err := q.ModifierMdp(ctx, donnees.ModifierMdpParams{Mdp: sql.NullString{String: empreinte, Valid: true}, ID: m.ID}); err != nil {
			return err
		}
		// Comme un changement dans l'appli : les appareils sont déconnectés.
		if err := q.SupprimerAbonnementsPushMembre(ctx, m.ID); err != nil {
			return err
		}
		return q.SupprimerSessionsMembre(ctx, m.ID)
	})
	return mdp, err
}

// modifierCompte : f change ce compte, dans une transaction.
func modifierCompte(cfg *config.Config, identifiant string, f func(context.Context, *donnees.Queries, donnees.Membre) error) (m donnees.Membre, err error) {
	// Ouvrir créerait une base vide au mauvais endroit.
	if _, err := os.Stat(filepath.Join(cfg.Donnees, base.NomFichier)); err != nil {
		return m, err
	}
	db, err := ouvrirBase(cfg)
	if err != nil {
		return m, err
	}
	defer db.Close()
	ctx, annuler := context.WithTimeout(context.Background(), time.Minute)
	defer annuler()
	if v, err := base.Version(ctx, db); err != nil {
		return m, err
	} else if v != base.VersionAttendue() {
		return m, fmt.Errorf("base en version %d, %d attendue : lancez d'abord le serveur une fois", v, base.VersionAttendue())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return m, err
	}
	defer func() { _ = tx.Rollback() }()
	q := donnees.New(tx)
	m, err = q.MembreParIdentifiant(ctx, sql.NullString{String: strings.TrimSpace(identifiant), Valid: true})
	if errors.Is(err, sql.ErrNoRows) {
		return m, fmt.Errorf("aucun compte « %s »", identifiant)
	} else if err != nil {
		return m, err
	}
	if err := f(ctx, q, m); err != nil {
		return m, err
	}
	return m, tx.Commit()
}

// dechiffrerCopie : FICHIER.db.gz.fcsav → FICHIER.db, à côté.
func dechiffrerCopie(entree string) int {
	cle, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("FC_SAUVEGARDE_CLE")))
	if err != nil || len(cle) != 32 {
		fmt.Fprintln(os.Stderr, "FC_SAUVEGARDE_CLE : la clé de chiffrement (32 octets en base64) est nécessaire")
		return 2
	}
	sortie := strings.TrimSuffix(entree, distant.Extension) + ".db"
	if sortie == entree+".db" {
		sortie = entree + ".dechiffre.db"
	}
	if err := distant.Dechiffrer(entree, sortie, cle); err != nil {
		fmt.Fprintln(os.Stderr, "déchiffrement :", err)
		return 1
	}
	fmt.Println("base déchiffrée :", sortie)
	fmt.Println("pour la remettre en place (serveur arrêté) : familycocon -restaurer", sortie)
	return 0
}
