-- Activites (judo, musique).

-- name: ActivitesFamille :many
SELECT * FROM activites WHERE famille_id = ? ORDER BY arretee, plier(nom), id;

-- name: ActiviteParID :one
SELECT * FROM activites WHERE id = ? AND famille_id = ?;

-- name: CompterActivites :one
SELECT count(*) FROM activites WHERE famille_id = ?;

-- name: CreerActivite :one
INSERT INTO activites (famille_id, membre_id, nom, club, contact_id, lieu, seances, prix, equipement, notes, arretee, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierActivite :exec
UPDATE activites SET membre_id = ?, nom = ?, club = ?, contact_id = ?, lieu = ?, seances = ?, prix = ?, equipement = ?, notes = ?, arretee = ?
WHERE id = ? AND famille_id = ?;

-- name: SupprimerActivite :exec
DELETE FROM activites WHERE id = ? AND famille_id = ?;

-- Un membre quitte la famille : ses activites s'arretent (rien n'est efface).
-- name: ArreterActivitesMembre :exec
UPDATE activites SET arretee = 1 WHERE famille_id = ? AND membre_id = ?;
