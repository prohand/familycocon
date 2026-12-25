-- Abonnements a un agenda externe (.ics).

-- name: AbonnementsIcs :many
SELECT * FROM agenda_abonnements WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: AbonnementIcsParID :one
SELECT * FROM agenda_abonnements WHERE id = ? AND famille_id = ?;

-- name: CompterAbonnementsIcs :one
SELECT count(*) FROM agenda_abonnements WHERE famille_id = ?;

-- name: CreerAbonnementIcs :one
INSERT INTO agenda_abonnements (famille_id, nom, url, genre, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?) RETURNING *;

-- name: SupprimerAbonnementIcs :exec
DELETE FROM agenda_abonnements WHERE id = ? AND famille_id = ?;

-- Le plus ancien a relire (toutes familles), s'il y en a un.
-- name: AbonnementIcsARelire :one
SELECT * FROM agenda_abonnements WHERE lu_le < ? ORDER BY lu_le LIMIT 1;

-- name: NoterLectureIcs :exec
UPDATE agenda_abonnements SET lu_le = ?, erreur = ?, nb = ? WHERE id = ?;

-- name: NoterEmpreinteIcs :exec
UPDATE agenda_abonnements SET empreinte = ? WHERE id = ?;

-- Avant de remettre les evenements relus.
-- name: EffacerEvenementsAbonnement :exec
DELETE FROM evenements WHERE abonnement_id = ?;

-- Vacances : seulement celles que le fichier relu couvre. Les plus anciennes
-- restent : le tour d'un covoiturage se recompte depuis son premier jour.
-- name: EffacerVacancesDepuis :exec
DELETE FROM evenements WHERE abonnement_id = sqlc.arg(abonnement_id) AND fin >= sqlc.arg(depuis);

-- Changement de zone : les vacances passees suivent (le nouveau fichier les
-- remplace s'il les contient).
-- name: GarderVacancesPassees :exec
UPDATE evenements SET abonnement_id = sqlc.arg(nouveau) WHERE abonnement_id = sqlc.arg(ancien) AND fin < sqlc.arg(maintenant);

-- name: CreerEvenementExterne :one
INSERT INTO evenements (famille_id, titre, lieu, note, debut, fin, journee, repetition, repetition_fin, abonnement_id, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: ExportAbonnementsIcs :many
-- Sans l adresse : elle peut contenir un jeton secret.
SELECT id, nom, lu_le, erreur, nb, cree_le FROM agenda_abonnements WHERE famille_id = ? ORDER BY id;
