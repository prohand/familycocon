-- Reserves : ce qu'il reste a la maison (congelateur, frigo, placard).

-- Les dates limites les plus proches d'abord.
-- name: ReservesFamille :many
SELECT * FROM reserves WHERE famille_id = ? ORDER BY limite = '', limite, plier(nom), id;

-- name: ReserveParID :one
SELECT * FROM reserves WHERE id = ? AND famille_id = ?;

-- name: CompterReserves :one
SELECT count(*) FROM reserves WHERE famille_id = ?;

-- name: CreerReserve :exec
INSERT INTO reserves (famille_id, nom, lieu, nombre, detail, limite, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ModifierReserve :exec
UPDATE reserves SET nom = ?, lieu = ?, nombre = ?, detail = ?, limite = ? WHERE id = ? AND famille_id = ?;

-- Une de plus ou de moins : jamais sous 1 (la derniere : " Fini ").
-- name: CompterReserveAutrement :execrows
UPDATE reserves SET nombre = nombre + sqlc.arg(delta) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id)
  AND nombre + sqlc.arg(delta) BETWEEN 1 AND 999;

-- name: SupprimerReserve :execrows
DELETE FROM reserves WHERE id = ? AND famille_id = ?;

-- name: ReservesLimites :many
SELECT * FROM reserves WHERE famille_id = sqlc.arg(famille_id) AND limite >= sqlc.arg(du) AND limite < sqlc.arg(au) ORDER BY limite, id;

-- name: ChercherReserves :many
SELECT * FROM reserves WHERE famille_id = sqlc.arg(famille_id) AND instr(plier(nom), plier(sqlc.arg(motif))) > 0
ORDER BY limite = '', limite, id LIMIT 8;
