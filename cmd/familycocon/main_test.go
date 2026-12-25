// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	"familycocon/internal/config"
)

// -reinitialiser-mfa, serveur lancé : le compte bloqué se connecte de nouveau
// avec son seul mot de passe ; les autres comptes ne changent pas.
func TestReinitialiserMFA(t *testing.T) {
	b := nouveauBanc(t)
	marie := b.parID["Marie"]
	b.sql(`UPDATE membres SET totp = 'JBSWY3DPEHPK3PXP' WHERE id = ?`, marie)
	b.sql(`INSERT INTO codes_secours (membre_id, empreinte, cree_le) VALUES (?, x'01', 1)`, marie)
	b.sql(`INSERT INTO passkeys (membre_id, identifiant, cle_publique, algorithme, domaine, nom, cree_le) VALUES (?, x'01', x'01', -7, 'ancienne.exemple', 'Tel', 1)`, marie)
	if err := reinitialiserMFA(b.a.Config, "personne"); err == nil || !strings.Contains(err.Error(), "aucun compte") {
		t.Fatalf("compte inconnu : %v", err)
	}
	if err := reinitialiserMFA(&config.Config{Donnees: t.TempDir()}, "marie"); err == nil {
		t.Fatal("base absente acceptée")
	}
	if s := b.un(`SELECT count(*) FROM passkeys`); s != "1" {
		t.Fatal("passkey retirée trop tôt")
	}
	if err := reinitialiserMFA(b.a.Config, " Marie "); err != nil {
		t.Fatal(err)
	}
	if s := b.un(`SELECT (SELECT count(*) FROM passkeys) || (SELECT count(*) FROM codes_secours) || (SELECT totp FROM membres WHERE id = ?)`, marie); s != "00" {
		t.Errorf("second facteur encore là : %s", s)
	}
	if _, page := b.marie.Get("/"); strings.Contains(page, "Bonjour Marie") {
		t.Error("session de Marie encore ouverte")
	}
	if _, page := b.lea.Get("/"); !strings.Contains(page, "Bonjour Léa") {
		t.Error("Léa déconnectée")
	}
	b.marie.Get("/connexion")
	if _, page := b.marie.Post("/connexion", map[string]string{"identifiant": "marie", "mdp": "un grand nid douillet"}); !strings.Contains(page, "Bonjour Marie") {
		t.Error("connexion par mot de passe impossible")
	}
}
