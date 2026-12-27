// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "testing"

// Le port par défaut écrit dans l'adresse est retiré, comme dans le navigateur :
// sinon l'origine ne correspond plus et toutes les passkeys sont refusées.
func TestPortParDefautRetire(t *testing.T) {
	for adresse, attendue := range map[string]string{
		"https://famille.exemple.fr:443":  "https://famille.exemple.fr",
		"https://famille.exemple.fr:443/": "https://famille.exemple.fr",
		"http://famille.exemple.fr:80":    "http://famille.exemple.fr",
		"https://[2001:db8::1]:443":       "https://[2001:db8::1]",
		"https://famille.exemple.fr:8443": "https://famille.exemple.fr:8443",
		"http://famille.exemple.fr:443":   "http://famille.exemple.fr:443",
	} {
		c, err := LireDepuis(envDe(map[string]string{"FC_URL_PUBLIQUE": adresse}))
		if err != nil {
			t.Fatal(err)
		}
		if c.URLPublique.String() != attendue {
			t.Errorf("%s : %s, attendu %s", adresse, c.URLPublique, attendue)
		}
	}
}

// Le contact donné comme une simple adresse de courriel reçoit « mailto: » :
// sans lui, le jeton VAPID n'est pas valable (RFC 8292).
func TestContactPushSansMailto(t *testing.T) {
	for donne, attendu := range map[string]string{
		"moi@exemple.fr":        "mailto:moi@exemple.fr",
		"mailto:moi@exemple.fr": "mailto:moi@exemple.fr",
		"https://exemple.fr/@x": "https://exemple.fr/@x",
	} {
		c, err := LireDepuis(envDe(map[string]string{"FC_CONTACT_PUSH": donne}))
		if err != nil {
			t.Fatal(err)
		}
		if c.ContactPush != attendu {
			t.Errorf("%s : %s, attendu %s", donne, c.ContactPush, attendu)
		}
	}
}
