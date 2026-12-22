// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"strings"
	"testing"
	"time"
)

func envDe(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestValeursParDefaut(t *testing.T) {
	c, err := LireDepuis(envDe(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Adresse != ":8080" || c.Inscriptions != InscriptionPremiere || c.CookieSecurise() {
		t.Fatalf("défauts inattendus : %+v", c)
	}
	if c.DureeSession != 90*24*time.Hour || c.SauvegardeNb != 7 || c.SauvegardeA != "03:30" {
		t.Fatalf("défauts inattendus : %+v", c)
	}
}

func TestLectureComplete(t *testing.T) {
	c, err := LireDepuis(envDe(map[string]string{
		"FC_URL_PUBLIQUE":     "https://famille.exemple.fr/",
		"FC_PROXYS":           "172.18.0.0/16, 10.0.0.5",
		"FC_INSCRIPTIONS":     "fermee",
		"FC_SAUVEGARDE_HEURE": "non",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.CookieSecurise() || c.URLPublique.String() != "https://famille.exemple.fr" {
		t.Fatalf("URL : %v", c.URLPublique)
	}
	if len(c.Proxys) != 2 || c.Proxys[1].Bits() != 32 {
		t.Fatalf("proxys : %v", c.Proxys)
	}
	if c.SauvegardeA != "" {
		t.Fatal("sauvegarde automatique non désactivée")
	}
	if c.ContactPush != "mailto:admin@famille.exemple.fr" {
		t.Fatal(c.ContactPush)
	}
}

func TestErreursRegroupees(t *testing.T) {
	_, err := LireDepuis(envDe(map[string]string{
		"FC_URL_PUBLIQUE": "famille.fr",
		"FC_PROXYS":       "pas-une-ip",
		"FC_INSCRIPTIONS": "peut-etre",
		"FC_NIVEAU_LOGS":  "bavard",
	}))
	if err == nil {
		t.Fatal("erreurs attendues")
	}
	for _, mot := range []string{"FC_URL_PUBLIQUE", "FC_PROXYS", "FC_INSCRIPTIONS", "FC_NIVEAU_LOGS"} {
		if !strings.Contains(err.Error(), mot) {
			t.Errorf("%s absent de : %v", mot, err)
		}
	}
}

func TestSessionMax(t *testing.T) {
	c, err := LireDepuis(envDe(nil))
	if err != nil || c.SessionMax != 365*24*time.Hour {
		t.Fatalf("défaut : %v %v", c.SessionMax, err)
	}
	// Plus court que la durée d'inactivité : refusé.
	if _, err := LireDepuis(envDe(map[string]string{"FC_DUREE_SESSION_JOURS": "90", "FC_SESSION_MAX_JOURS": "30"})); err == nil || !strings.Contains(err.Error(), "FC_SESSION_MAX_JOURS") {
		t.Fatalf("30 < 90 accepté : %v", err)
	}
}

// Réglages acceptés autrefois mais inutilisables : refusés au démarrage.
func TestCheminsRefuses(t *testing.T) {
	if _, err := LireDepuis(envDe(map[string]string{"FC_URL_PUBLIQUE": "https://exemple.fr/cocon"})); err == nil || !strings.Contains(err.Error(), "sans chemin") {
		t.Fatalf("adresse avec chemin acceptée : %v", err)
	}
	for _, d := range []string{"/donnees?x", "/l'appli", "/a#b"} {
		if _, err := LireDepuis(envDe(map[string]string{"FC_DONNEES": d})); err == nil || !strings.Contains(err.Error(), "FC_DONNEES") {
			t.Fatalf("FC_DONNEES=%q accepté : %v", d, err)
		}
	}
}

// Copie hors de la maison : tout ou rien, et jamais sans clé de chiffrement.
func TestS3(t *testing.T) {
	c, err := LireDepuis(envDe(nil))
	if err != nil || c.S3 != nil {
		t.Fatalf("sans FC_S3_SEAU, pas d'envoi : %v", err)
	}
	cle := "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // 32 octets (exemple)
	c, err = LireDepuis(envDe(map[string]string{"FC_S3_ADRESSE": "https://s3.fr-par.scw.cloud/", "FC_S3_REGION": "fr-par",
		"FC_S3_SEAU": "famille-martin", "FC_S3_CLE": "AK", "FC_S3_SECRET": "xyz", "FC_SAUVEGARDE_CLE": cle}))
	if err != nil || c.S3 == nil || c.S3.Adresse != "https://s3.fr-par.scw.cloud" || c.S3.Prefixe != "familycocon/" || len(c.CleSauvegarde) != 32 {
		t.Fatalf("lecture : %v %+v", err, c.S3)
	}
	_, err = LireDepuis(envDe(map[string]string{"FC_S3_ADRESSE": "ftp://x", "FC_S3_SEAU": "Mauvais_Nom", "FC_SAUVEGARDE_CLE": "court"}))
	for _, m := range []string{"FC_S3_ADRESSE", "FC_S3_REGION", "FC_S3_SEAU", "FC_SAUVEGARDE_CLE"} {
		if err == nil || !strings.Contains(err.Error(), m) {
			t.Errorf("erreur attendue pour %s : %v", m, err)
		}
	}
}

func TestJetonMetriques(t *testing.T) {
	for jeton, bon := range map[string]bool{"": true, "court": false, "avec une espace dans le jeton": false, "0123456789abcdef0123456789abcdef": true} {
		c, err := LireDepuis(func(n string) string {
			if n == "FC_METRICS_JETON" {
				return jeton
			}
			return ""
		})
		if (err == nil) != bon || (bon && c.JetonMetriques != jeton) {
			t.Errorf("%q : %v", jeton, err)
		}
		if err != nil && strings.Contains(err.Error(), jeton) {
			t.Error("le jeton est écrit dans l'erreur")
		}
	}
}
