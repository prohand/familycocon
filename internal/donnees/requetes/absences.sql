-- Absences des membres (agenda, tour de role des taches).

-- Celles qui ne sont pas finies le jour depuis.
-- name: AbsencesDepuis :many
SELECT a.* FROM absences a JOIN membres m ON m.id = a.membre_id
WHERE a.famille_id = sqlc.arg(famille_id) AND a.au >= sqlc.arg(depuis) AND m.actif = 1 ORDER BY a.du, a.id;

-- name: AbsenceParID :one
SELECT * FROM absences WHERE id = ? AND famille_id = ?;

-- name: CompterAbsences :one
SELECT count(*) FROM absences WHERE famille_id = ? AND au >= ?;

-- name: CreerAbsence :exec
INSERT INTO absences (famille_id, membre_id, du, au, motif, cree_par, cree_le, voyage_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: SupprimerAbsence :exec
DELETE FROM absences WHERE id = ? AND famille_id = ?;

-- Membre qui quitte la famille.
-- name: SupprimerAbsencesMembre :exec
DELETE FROM absences WHERE famille_id = ? AND membre_id = ?;

-- Menage : les absences finies depuis longtemps.
-- name: SupprimerAbsencesFinies :exec
DELETE FROM absences WHERE au < ?;

-- name: ExportAbsences :many
SELECT * FROM absences WHERE famille_id = ? ORDER BY du, id;

-- name: SupprimerAbsencesVoyage :exec
DELETE FROM absences WHERE famille_id = ? AND voyage_id = ?;

-- name: CompterAbsencesVoyage :one
SELECT count(*) FROM absences WHERE famille_id = ? AND voyage_id = ?;

-- name: AbsencesVoyage :many
SELECT membre_id FROM absences WHERE famille_id = ? AND voyage_id = ?;

-- name: RenommerAbsencesVoyage :exec
UPDATE absences SET motif = ? WHERE famille_id = ? AND voyage_id = ?;
