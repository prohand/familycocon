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

// -nouveau-mot-de-passe, serveur lancé : l'ancien ne marche plus, le nouveau
// oui, et le second facteur reste. Un compte à code PIN est refusé.
func TestNouveauMotDePasse(t *testing.T) {
	b := nouveauBanc(t)
	if _, err := nouveauMotDePasse(b.a.Config, "personne"); err == nil || !strings.Contains(err.Error(), "aucun compte") {
		t.Fatalf("compte inconnu : %v", err)
	}
	b.sql(`UPDATE membres SET identifiant = 'lea', mdp = NULL WHERE id = ?`, b.parID["Léa"])
	if _, err := nouveauMotDePasse(b.a.Config, "lea"); err == nil || !strings.Contains(err.Error(), "PIN") {
		t.Fatalf("compte à code PIN : %v", err)
	}
	b.sql(`INSERT INTO codes_secours (membre_id, empreinte, cree_le) VALUES (?, x'01', 1)`, b.parID["Marie"])
	mdp, err := nouveauMotDePasse(b.a.Config, " Marie ")
	if err != nil || len(mdp) != 19 {
		t.Fatalf("%d caractères, %v", len(mdp), err)
	}
	if s := b.un(`SELECT count(*) FROM codes_secours`); s != "1" {
		t.Error("second facteur touché")
	}
	if _, page := b.marie.Get("/"); strings.Contains(page, "Bonjour Marie") {
		t.Error("session de Marie encore ouverte")
	}
	if _, page := b.lea.Get("/"); !strings.Contains(page, "Bonjour Léa") {
		t.Error("Léa déconnectée")
	}
	for _, x := range []struct {
		mdp string
		bon bool
	}{{"un grand nid douillet", false}, {mdp, true}} {
		b.marie.Get("/connexion")
		if _, page := b.marie.Post("/connexion", map[string]string{"identifiant": "marie", "mdp": x.mdp}); strings.Contains(page, "Bonjour Marie") != x.bon {
			t.Errorf("connexion : attendu %v", x.bon)
		}
	}
}
