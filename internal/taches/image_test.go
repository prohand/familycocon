// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import "testing"

// Le ✅ par défaut n'est pas montré : à côté d'une tâche pas faite, il laisse
// croire qu'elle l'est.
func TestImageTache(t *testing.T) {
	for titre, veut := range map[string]string{"Ranger la chambre": "🧸", "Politesse": ""} {
		if a := image(DevinerEmoji(titre)); a != veut {
			t.Errorf("%s : %q, voulu %q", titre, a, veut)
		}
	}
}
