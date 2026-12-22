-- Objets pretes ou empruntes.

-- En cours d'abord (retour le plus proche), puis les rendus recents.
-- name: PretsFamille :many
SELECT * FROM prets WHERE famille_id = ? ORDER BY rendu_le <> '', rendu_le DESC, retour = '', retour, depuis, id LIMIT 500;

-- name: PretParID :one
SELECT * FROM prets WHERE id = ? AND famille_id = ?;

-- name: CompterPrets :one
SELECT count(*) FROM prets WHERE famille_id = ?;

-- name: CreerPret :exec
INSERT INTO prets (famille_id, objet, emprunte, qui, depuis, retour, cree_par, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierPret :exec
UPDATE prets SET objet = ?, emprunte = ?, qui = ?, depuis = ?, retour = ? WHERE id = ? AND famille_id = ?;

-- name: RendrePret :exec
UPDATE prets SET rendu_le = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerPret :exec
DELETE FROM prets WHERE id = ? AND famille_id = ?;

-- name: PretsRetours :many
SELECT * FROM prets WHERE famille_id = sqlc.arg(famille_id) AND rendu_le = '' AND retour >= sqlc.arg(du) AND retour < sqlc.arg(au) ORDER BY retour, id;

-- Menage : rendus depuis longtemps.
-- name: OublierPrets :exec
DELETE FROM prets WHERE rendu_le <> '' AND rendu_le < ?;

-- name: ExportPrets :many
SELECT * FROM prets WHERE famille_id = ? ORDER BY id;

-- name: ChercherPrets :many
SELECT * FROM prets WHERE famille_id = sqlc.arg(famille_id)
  AND (instr(plier(objet), plier(sqlc.arg(motif))) > 0 OR instr(plier(qui), plier(sqlc.arg(motif))) > 0)
ORDER BY rendu_le <> '', id DESC LIMIT 8;
