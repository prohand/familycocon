-- Liens de la baby-sitter.

-- name: SoireesFamille :many
SELECT * FROM soirees WHERE famille_id = ? AND expire_le > ? ORDER BY expire_le, id;

-- name: CompterSoirees :one
SELECT count(*) FROM soirees WHERE famille_id = ? AND expire_le > ?;

-- name: CreerSoiree :exec
INSERT INTO soirees (famille_id, empreinte, nom, consignes, wifi, programme, medicaments, expire_le, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- Le lien marche tant qu'il n'a pas expire et que le parent qui l'a fait est
-- toujours un parent de la famille.
-- name: SoireeParEmpreinte :one
SELECT s.* FROM soirees s JOIN membres m ON m.id = s.cree_par
WHERE s.empreinte = ? AND s.expire_le > ? AND m.actif = 1 AND m.role = 'parent' AND m.famille_id = s.famille_id;

-- name: OuvrirSoiree :exec
UPDATE soirees SET ouvert_le = ? WHERE id = ?;

-- name: SupprimerSoiree :exec
DELETE FROM soirees WHERE id = ? AND famille_id = ?;

-- name: SupprimerSoireesDe :exec
DELETE FROM soirees WHERE famille_id = ? AND cree_par = ?;

-- name: OublierSoirees :exec
DELETE FROM soirees WHERE expire_le <= ?;
