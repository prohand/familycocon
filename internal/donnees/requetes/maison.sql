-- Allergies, tailles et Wi-Fi des invites.

-- name: AllergiesFamille :many
SELECT * FROM allergies WHERE famille_id = ? ORDER BY membre_id;

-- name: EnregistrerAllergies :exec
INSERT INTO allergies (membre_id, famille_id, texte) VALUES (?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET texte = excluded.texte
WHERE allergies.famille_id = excluded.famille_id;

-- name: SupprimerAllergies :exec
DELETE FROM allergies WHERE membre_id = ? AND famille_id = ?;

-- name: TaillesFamille :many
SELECT * FROM tailles WHERE famille_id = ? ORDER BY membre_id;

-- name: EnregistrerTailles :exec
INSERT INTO tailles (membre_id, famille_id, haut, bas, chaussures, note, modifie_le) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET haut = excluded.haut, bas = excluded.bas, chaussures = excluded.chaussures,
  note = excluded.note, modifie_le = excluded.modifie_le
WHERE tailles.famille_id = excluded.famille_id;

-- name: SupprimerTailles :exec
DELETE FROM tailles WHERE membre_id = ? AND famille_id = ?;

-- name: WifiFamille :one
SELECT * FROM wifi WHERE famille_id = ?;

-- name: EnregistrerWifi :exec
INSERT INTO wifi (famille_id, nom, cle, cache) VALUES (?, ?, ?, ?)
ON CONFLICT (famille_id) DO UPDATE SET nom = excluded.nom, cle = excluded.cle, cache = excluded.cache;

-- name: SupprimerWifi :exec
DELETE FROM wifi WHERE famille_id = ?;

-- Export : sans la cle.
-- name: ExportWifi :many
SELECT nom, cache FROM wifi WHERE famille_id = ?;
