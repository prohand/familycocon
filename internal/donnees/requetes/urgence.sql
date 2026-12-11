-- Fiche urgence / baby-sitter.

-- name: LireUrgence :one
SELECT * FROM urgence WHERE famille_id = ?;

-- name: EnregistrerUrgence :exec
INSERT INTO urgence (famille_id, adresse, joindre, medecin, medecin_tel, ecole, ecole_tel, antipoison, consignes, modifie_le, modifie_par)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (famille_id) DO UPDATE SET adresse = excluded.adresse, joindre = excluded.joindre,
  medecin = excluded.medecin, medecin_tel = excluded.medecin_tel, ecole = excluded.ecole,
  ecole_tel = excluded.ecole_tel, antipoison = excluded.antipoison, consignes = excluded.consignes,
  modifie_le = excluded.modifie_le, modifie_par = excluded.modifie_par;

-- name: SanteFamille :many
SELECT membre_id, sante FROM urgence_sante WHERE famille_id = ?;

-- Le membre est deja verifie (enfant actif de la famille).
-- name: EnregistrerSante :exec
INSERT INTO urgence_sante (membre_id, famille_id, sante) VALUES (?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET sante = excluded.sante
WHERE urgence_sante.famille_id = excluded.famille_id;

-- name: SupprimerSante :exec
DELETE FROM urgence_sante WHERE membre_id = ? AND famille_id = ?;
