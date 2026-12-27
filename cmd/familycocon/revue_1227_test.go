// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"

	"familycocon/internal/base"
	"familycocon/internal/config"
)

// -sauvegarde avec un mauvais FC_DONNEES : une erreur, pas la copie d'une
// base vide annoncée comme faite.
func TestSauvegardeSansBase(t *testing.T) {
	dossier := t.TempDir()
	if err := sauvegarder(&config.Config{Donnees: dossier}, "copie.db"); err == nil {
		t.Error("base absente : sauvegarde annoncée comme faite")
	}
	for _, f := range []string{base.NomFichier, "sauvegardes/copie.db"} {
		if _, err := os.Stat(filepath.Join(dossier, f)); err == nil {
			t.Errorf("%s créé", f)
		}
	}
	// Avec une base : la copie est bien faite.
	b := nouveauBanc(t)
	if err := sauvegarder(b.a.Config, "copie.db"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.a.Config.Donnees, "sauvegardes", "copie.db")); err != nil {
		t.Error(err)
	}
}
