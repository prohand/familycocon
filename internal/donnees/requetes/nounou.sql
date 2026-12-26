-- Heures de la nounou.

-- name: NounousFamille :many
SELECT * FROM nounous WHERE famille_id = ? ORDER BY id;

-- name: CreerNounou :one
INSERT INTO nounous (famille_id, nom, cree_le) VALUES (?, ?, ?) RETURNING id;

-- name: RenommerNounou :exec
UPDATE nounous SET nom = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerNounou :exec
DELETE FROM nounous WHERE id = ? AND famille_id = ?;

-- name: HeuresNounou :many
SELECT * FROM nounous_heures WHERE nounou_id = sqlc.arg(nounou_id) AND jour >= sqlc.arg(du) AND jour <= sqlc.arg(au) ORDER BY jour, arrivee, id;

-- Arrivees sans depart (la derniere d'abord).
-- name: HeuresOuvertes :many
SELECT h.* FROM nounous_heures h JOIN nounous n ON n.id = h.nounou_id
WHERE n.famille_id = ? AND h.depart = '' ORDER BY h.jour DESC, h.arrivee DESC, h.id DESC;

-- name: CreerHeures :execrows
INSERT INTO nounous_heures (nounou_id, jour, arrivee, depart, note)
SELECT sqlc.arg(nounou_id), sqlc.arg(jour), sqlc.arg(arrivee), sqlc.arg(depart), sqlc.arg(note)
WHERE NOT EXISTS (SELECT 1 FROM nounous_heures h WHERE h.nounou_id = sqlc.arg(nounou_id) AND h.jour = sqlc.arg(jour) AND h.arrivee = sqlc.arg(arrivee));

-- Une seule fois : 0 ligne si le depart est deja note.
-- name: NoterDepart :execrows
UPDATE nounous_heures SET depart = ? WHERE id = ? AND nounou_id = ? AND depart = '';

-- Depart touche par erreur dans la minute de l'arrivee : la ligne est rouverte.
-- name: RouvrirHeures :execrows
UPDATE nounous_heures SET depart = '' WHERE nounou_id = ? AND jour = ? AND arrivee = ? AND depart = arrivee;

-- name: ModifierHeures :execrows
UPDATE nounous_heures SET jour = ?, arrivee = ?, depart = ?, note = ? WHERE id = ? AND nounou_id = ?;

-- name: SupprimerHeures :execrows
DELETE FROM nounous_heures WHERE id = ? AND nounou_id = ?;

-- name: ExportNounousHeures :many
SELECT h.* FROM nounous_heures h JOIN nounous n ON n.id = h.nounou_id WHERE n.famille_id = ? ORDER BY h.id;

-- name: HeuresParID :one
SELECT * FROM nounous_heures WHERE id = ? AND nounou_id = ?;
