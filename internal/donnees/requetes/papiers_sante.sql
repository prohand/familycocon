-- Papiers de la famille (parents seulement).

-- name: PapiersFamille :many
SELECT * FROM papiers WHERE famille_id = ? ORDER BY fin = '', fin, id;

-- name: PapierParID :one
SELECT * FROM papiers WHERE id = ? AND famille_id = ?;

-- name: CreerPapier :one
INSERT INTO papiers (famille_id, membre_id, titulaire, genre, numero, fin, avance_mois, rangement, notes, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierPapier :exec
UPDATE papiers SET membre_id = ?, titulaire = ?, genre = ?, numero = ?, fin = ?, avance_mois = ?, rangement = ?, notes = ?
WHERE id = ? AND famille_id = ?;

-- name: SupprimerPapier :exec
DELETE FROM papiers WHERE id = ? AND famille_id = ?;

-- Membre qui quitte la famille (desactive) : ses papiers gardent son prenom
-- ecrit a la main (sinon ils restaient sans titulaire).
-- name: LibererPapiersMembre :exec
UPDATE papiers SET titulaire = coalesce((SELECT m.nom FROM membres m WHERE m.id = papiers.membre_id), titulaire), membre_id = NULL
WHERE papiers.famille_id = ? AND papiers.membre_id = ?;

-- name: CompterPapiers :one
SELECT count(*) FROM papiers WHERE famille_id = ?;

-- name: ExportPapiers :many
SELECT * FROM papiers WHERE famille_id = ?;

-- Sante : taille et poids d'un membre, du plus recent au plus ancien.

-- name: MesuresMembre :many
SELECT * FROM sante_mesures WHERE famille_id = ? AND membre_id = ? ORDER BY jour DESC, id DESC LIMIT 200;

-- name: AjouterMesure :one
INSERT INTO sante_mesures (famille_id, membre_id, jour, taille_mm, poids_g, cree_le)
VALUES (?, ?, ?, ?, ?, ?) RETURNING *;

-- name: SupprimerMesure :exec
DELETE FROM sante_mesures WHERE id = ? AND famille_id = ?;

-- Membre qui quitte la famille (desactive : ON DELETE CASCADE ne joue pas).
-- name: SupprimerMesuresMembre :exec
DELETE FROM sante_mesures WHERE famille_id = ? AND membre_id = ?;

-- name: CompterMesuresMembre :one
SELECT count(*) FROM sante_mesures WHERE famille_id = ? AND membre_id = ?;

-- name: ExportMesures :many
SELECT * FROM sante_mesures WHERE famille_id = ?;
