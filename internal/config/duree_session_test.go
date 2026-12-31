// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "testing"

// 400 jours sont permis : le serveur démarre même si la durée maximale (un an
// au départ) n'est pas réglée aussi.
func TestDureeSessionPlusDUnAn(t *testing.T) {
	c, err := LireDepuis(envDe(map[string]string{"FC_DUREE_SESSION_JOURS": "400"}))
	if err != nil {
		t.Fatalf("durée permise, serveur qui ne démarre pas : %v", err)
	}
	if c.SessionMax < c.DureeSession {
		t.Errorf("durée maximale %v plus courte que la durée %v", c.SessionMax, c.DureeSession)
	}
	if c, err = LireDepuis(envDe(nil)); err != nil || c.SessionMax.Hours() != 365*24 {
		t.Errorf("réglages de départ : %v, %v", c.SessionMax, err)
	}
}
