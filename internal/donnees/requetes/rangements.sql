-- Ou c'est range. parent : 1 si le membre est un parent (voit tout).

-- name: RangementsVisibles :many
SELECT * FROM rangements WHERE famille_id = sqlc.arg(famille_id) AND (parents = 0 OR sqlc.arg(parent) = 1)
ORDER BY plier(lieu), lieu, plier(quoi), id LIMIT 2000;

-- name: RangementParID :one
SELECT * FROM rangements WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR sqlc.arg(parent) = 1);

-- name: CompterRangements :one
SELECT count(*) FROM rangements WHERE famille_id = sqlc.arg(famille_id) AND (parents = 0 OR sqlc.arg(parent) = 1);

-- name: CreerRangement :exec
INSERT INTO rangements (famille_id, quoi, lieu, note, parents, cree_par, modifie_le) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ModifierRangement :exec
UPDATE rangements SET quoi = ?, lieu = ?, note = ?, parents = ?, modifie_le = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerRangement :exec
DELETE FROM rangements WHERE id = ? AND famille_id = ?;

-- Tout un endroit change de nom, ou un carton change de place : ce qui est
-- cache aux enfants suit, si le membre y voit au moins un objet.
-- name: DeplacerRangements :execrows
UPDATE rangements SET lieu = sqlc.arg(nouveau), modifie_le = sqlc.arg(modifie_le)
WHERE rangements.famille_id = sqlc.arg(famille_id) AND rangements.lieu = sqlc.arg(ancien)
  AND (sqlc.arg(parent) = 1 OR EXISTS (SELECT 1 FROM rangements r WHERE r.famille_id = sqlc.arg(famille_id) AND r.lieu = sqlc.arg(ancien) AND r.parents = 0));

-- name: ExportRangements :many
SELECT * FROM rangements WHERE famille_id = ? ORDER BY id;

-- name: ChercherRangements :many
SELECT * FROM rangements WHERE famille_id = sqlc.arg(famille_id) AND (parents = 0 OR sqlc.arg(parent) = 1)
  AND (instr(plier(quoi), plier(sqlc.arg(motif))) > 0 OR instr(plier(lieu), plier(sqlc.arg(motif))) > 0 OR instr(plier(note), plier(sqlc.arg(motif))) > 0)
ORDER BY plier(quoi), id LIMIT 9;
