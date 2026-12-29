-- Compteurs (eau, electricite, gaz) et leurs releves.

-- name: CompteursFamille :many
SELECT * FROM compteurs WHERE famille_id = ? ORDER BY id;

-- name: CompteurParID :one
SELECT * FROM compteurs WHERE id = ? AND famille_id = ?;

-- name: CompterCompteurs :one
SELECT count(*) FROM compteurs WHERE famille_id = ?;

-- name: CreerCompteur :one
INSERT INTO compteurs (famille_id, nom, genre, unite, prix, cree_le) VALUES (?, ?, ?, ?, ?, ?) RETURNING id;

-- Le meme compteur ajoute a l'instant (double envoi) : son id, 0 sinon.
-- name: CompteurIdentiqueRecent :one
SELECT CAST(coalesce(max(id), 0) AS INTEGER) FROM compteurs
WHERE famille_id = ? AND nom = ? AND genre = ? AND unite = ? AND prix = ? AND cree_le >= ?;

-- name: ModifierCompteur :exec
UPDATE compteurs SET nom = ?, unite = ?, prix = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerCompteur :exec
DELETE FROM compteurs WHERE id = ? AND famille_id = ?;

-- name: RelevesFamille :many
SELECT r.* FROM compteurs_releves r JOIN compteurs c ON c.id = r.compteur_id WHERE c.famille_id = ? ORDER BY r.compteur_id, r.jour, r.neuf;

-- Un seul releve par jour : le dernier ecrit compte. Le jour ou le compteur est
-- remplace, deux : l'ancien, puis le neuf.
-- name: NoterReleve :exec
INSERT INTO compteurs_releves (compteur_id, jour, valeur, neuf) VALUES (?, ?, ?, ?)
ON CONFLICT (compteur_id, jour, neuf) DO UPDATE SET valeur = excluded.valeur;

-- name: SupprimerReleve :execrows
DELETE FROM compteurs_releves WHERE compteurs_releves.id = sqlc.arg(id) AND compteur_id = sqlc.arg(compteur_id)
  AND EXISTS (SELECT 1 FROM compteurs c WHERE c.id = sqlc.arg(compteur_id) AND c.famille_id = sqlc.arg(famille_id));

-- name: ReleveNeuf :exec
UPDATE OR IGNORE compteurs_releves SET neuf = 1 WHERE compteurs_releves.id = ? AND compteur_id = ?;

-- Le dernier releve de chaque compteur (rappel du suivant).
-- name: DerniersReleves :many
SELECT c.id, c.nom, c.genre, CAST(coalesce(max(r.jour), '') AS TEXT) AS jour FROM compteurs c
LEFT JOIN compteurs_releves r ON r.compteur_id = c.id WHERE c.famille_id = ? GROUP BY c.id ORDER BY c.id;
