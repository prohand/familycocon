-- Corbeille de 30 jours : voir internal/appli/corbeille.go.

-- name: AjouterCorbeille :one
INSERT INTO corbeille (famille_id, genre, titre, prive_de, supprime_par, supprime_le, contenu, objet_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: AjouterFichierCorbeille :exec
INSERT INTO corbeille_fichiers (corbeille_id, famille_id, fichier, taille) VALUES (?, ?, ?, ?);

-- Ce que ce membre peut voir : ses notes privees, et le reste s'il est parent.
-- name: ListerCorbeille :many
SELECT k.id, k.genre, k.titre, k.prive_de, k.supprime_par, k.supprime_le,
  CAST((SELECT count(*) FROM corbeille_fichiers f WHERE f.corbeille_id = k.id) AS INTEGER) AS fichiers
FROM corbeille k
WHERE k.famille_id = sqlc.arg(famille_id) AND k.supprime_le >= sqlc.arg(depuis)
  AND (k.prive_de = sqlc.arg(membre) OR (k.prive_de = 0 AND CAST(sqlc.arg(parent) AS INTEGER) = 1))
ORDER BY k.supprime_le DESC, k.id DESC;

-- supprime_le sert de temoin : SQLite redonne l'id d'une ligne supprimee.
-- name: CorbeilleParID :one
SELECT * FROM corbeille WHERE id = ? AND famille_id = ? AND supprime_le = ?;

-- name: FichiersCorbeille :many
SELECT famille_id, fichier FROM corbeille_fichiers WHERE corbeille_id = ?;

-- name: SupprimerCorbeille :exec
DELETE FROM corbeille WHERE id = ? AND famille_id = ?;

-- Genre et objet d'un element (objet reste dans sa table : une tache).
-- name: ObjetCorbeille :one
SELECT genre, objet_id FROM corbeille WHERE id = ? AND famille_id = ?;

-- name: CorbeillePerimee :many
SELECT id, famille_id FROM corbeille WHERE supprime_le < ? ORDER BY id LIMIT 500;

-- Au-dela des N plus recents d'un membre (garde-fou).
-- name: CorbeilleEnTrop :many
SELECT id, famille_id FROM corbeille WHERE famille_id = sqlc.arg(famille_id) AND supprime_par = sqlc.arg(membre)
ORDER BY supprime_le DESC, id DESC LIMIT 100 OFFSET sqlc.arg(garder);

-- Membre qui quitte la famille : personne d'autre ne peut voir ces lignes.
-- name: CorbeillePriveeMembre :many
SELECT id, famille_id FROM corbeille WHERE famille_id = ? AND prive_de = ?;

-- name: ExportCorbeille :many
SELECT genre, titre, supprime_par, supprime_le, contenu FROM corbeille
WHERE famille_id = sqlc.arg(famille_id) AND prive_de IN (0, sqlc.arg(membre)) ORDER BY id;
