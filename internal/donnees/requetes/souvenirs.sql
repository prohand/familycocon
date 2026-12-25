-- Petits souvenirs.

-- name: SouvenirsFamille :many
SELECT * FROM souvenirs WHERE famille_id = ? ORDER BY jour DESC, id DESC;

-- Ceux du meme jour, les annees d'avant. mois_jour : " -12-22 " ; aussi : le
-- 28 fevrier d'une annee sans 29, " -02-29 " (sinon le meme mois_jour).
-- name: SouvenirsDuJour :many
SELECT * FROM souvenirs WHERE famille_id = sqlc.arg(famille_id) AND (substr(jour, 5) = sqlc.arg(mois_jour) OR substr(jour, 5) = sqlc.arg(aussi)) AND jour < sqlc.arg(jour)
ORDER BY jour DESC, id DESC LIMIT 5;

-- name: SouvenirParID :one
SELECT * FROM souvenirs WHERE id = ? AND famille_id = ?;

-- name: CompterSouvenirs :one
SELECT count(*) FROM souvenirs WHERE famille_id = ?;

-- name: CreerSouvenir :exec
INSERT INTO souvenirs (famille_id, membre_id, genre, texte, jour, cree_par, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ModifierSouvenir :exec
UPDATE souvenirs SET membre_id = ?, genre = ?, texte = ?, jour = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerSouvenir :exec
DELETE FROM souvenirs WHERE id = ? AND famille_id = ?;
