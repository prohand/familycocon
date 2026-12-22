-- Emploi du temps des enfants.

-- name: CoursFamille :many
SELECT * FROM ecole_cours WHERE famille_id = ? ORDER BY membre_id, jour, debut, fin, semaine, id;

-- name: CoursParID :one
SELECT * FROM ecole_cours WHERE id = ? AND famille_id = ?;

-- name: CompterCours :one
SELECT count(*) FROM ecole_cours WHERE famille_id = ? AND membre_id = ?;

-- name: CreerCours :exec
INSERT INTO ecole_cours (famille_id, membre_id, jour, debut, fin, nom, salle, semaine, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierCours :exec
UPDATE ecole_cours SET jour = ?, debut = ?, fin = ?, nom = ?, salle = ?, semaine = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerCours :exec
DELETE FROM ecole_cours WHERE id = ? AND famille_id = ?;

-- name: SupprimerCoursMembre :exec
DELETE FROM ecole_cours WHERE famille_id = ? AND membre_id = ?;

-- name: SemainesEcole :many
SELECT * FROM ecole_semaines WHERE famille_id = ?;

-- name: ReglerSemaineEcole :exec
INSERT INTO ecole_semaines (membre_id, famille_id, lundi_a) VALUES (?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET lundi_a = excluded.lundi_a;

-- name: RetirerSemaineEcole :exec
DELETE FROM ecole_semaines WHERE famille_id = ? AND membre_id = ?;

-- name: ChercherCours :many
SELECT c.id, c.nom, c.jour, c.debut, c.membre_id, m.nom AS prenom FROM ecole_cours c JOIN membres m ON m.id = c.membre_id
WHERE c.famille_id = sqlc.arg(famille_id) AND instr(plier(c.nom), plier(sqlc.arg(motif))) > 0
ORDER BY c.membre_id, c.jour, c.debut LIMIT 8;
