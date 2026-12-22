-- Colis attendus. Un colis prive (cadeau) n'est vu que par qui l'a note.

-- name: ColisVisibles :many
SELECT * FROM colis WHERE famille_id = sqlc.arg(famille_id) AND (prive = 0 OR cree_par = sqlc.arg(membre))
ORDER BY recu_le <> '', recu_le DESC, limite = '', limite, prevu = '', prevu, id LIMIT 300;

-- name: ColisParID :one
SELECT * FROM colis WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (prive = 0 OR cree_par = sqlc.arg(membre));

-- name: CompterColis :one
SELECT count(*) FROM colis WHERE famille_id = ?;

-- name: CreerColis :exec
INSERT INTO colis (famille_id, quoi, de, lieu, prevu, limite, code, lien, arrive, prive, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierColis :exec
UPDATE colis SET quoi = ?, de = ?, lieu = ?, prevu = ?, limite = ?, code = ?, lien = ?, arrive = ?, prive = ? WHERE id = ? AND famille_id = ?;

-- name: RecevoirColis :exec
UPDATE colis SET recu_le = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerColis :exec
DELETE FROM colis WHERE id = ? AND famille_id = ?;

-- Pas encore recus, avec une date.
-- name: ColisDates :many
SELECT * FROM colis WHERE famille_id = ? AND recu_le = '' AND (prevu <> '' OR limite <> '') ORDER BY id;

-- name: OublierColis :exec
DELETE FROM colis WHERE recu_le <> '' AND recu_le < ?;

-- name: SupprimerColisPrives :exec
DELETE FROM colis WHERE famille_id = ? AND cree_par = ? AND prive = 1;

-- name: ChercherColis :many
SELECT * FROM colis WHERE famille_id = sqlc.arg(famille_id) AND (prive = 0 OR cree_par = sqlc.arg(membre))
  AND (instr(plier(quoi), plier(sqlc.arg(motif))) > 0 OR instr(plier(de), plier(sqlc.arg(motif))) > 0)
ORDER BY recu_le <> '', id DESC LIMIT 8;
