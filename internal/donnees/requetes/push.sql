-- Notifications Web Push.

-- name: LireServeur :one
SELECT valeur FROM serveur WHERE nom = ?;

-- name: EcrireServeur :exec
INSERT INTO serveur (nom, valeur) VALUES (?, ?) ON CONFLICT (nom) DO NOTHING;

-- Petite valeur du serveur, remplacee si elle existe (dernier jour des rappels).
-- name: NoterServeur :exec
INSERT INTO serveur (nom, valeur) VALUES (?, ?) ON CONFLICT (nom) DO UPDATE SET valeur = excluded.valeur;

-- Un reabonnement garde la ligne (et son id) mais remet cree_le a la date
-- du jour : cree_le est la date du dernier abonnement de l'appareil, qui
-- sert a garder les appareils les plus recents (GarderDerniersAbonnements).
-- name: Abonner :exec
INSERT INTO abonnements_push (membre_id, adresse, p256dh, auth, cree_le) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (adresse) DO UPDATE SET membre_id = excluded.membre_id, p256dh = excluded.p256dh, auth = excluded.auth,
  cree_le = excluded.cree_le;

-- name: Desabonner :exec
DELETE FROM abonnements_push WHERE adresse = ? AND membre_id = ?;

-- name: SupprimerAbonnement :exec
DELETE FROM abonnements_push WHERE id = ?;

-- name: CompterAbonnements :one
SELECT count(*) FROM abonnements_push WHERE membre_id = ?;

-- name: AbonnementsFamille :many
SELECT abonnements_push.id, abonnements_push.adresse, abonnements_push.p256dh, abonnements_push.auth,
       membres.id AS membre_id, membres.push_modules, membres.role, membres.calme_debut, membres.calme_fin,
       membres.modules_caches
FROM abonnements_push JOIN membres ON membres.id = abonnements_push.membre_id
WHERE membres.famille_id = ? AND membres.actif = 1 AND membres.id <> sqlc.arg(auteur);

-- name: ModifierPushModules :exec
UPDATE membres SET push_modules = ? WHERE id = ?;

-- name: SupprimerAbonnementsPushMembre :exec
DELETE FROM abonnements_push WHERE membre_id = ?;

-- Mot de passe change : seul l'appareil qui le change garde les siennes
-- (adresse vide ou inconnue : aucun).
-- name: SupprimerAutresAbonnementsPush :exec
DELETE FROM abonnements_push WHERE membre_id = ? AND adresse <> ?;

-- Les appareils abonnes (ou reabonnes) le plus recemment sont gardes :
-- tri sur la date, pas sur l'id (un reabonnement garde son ancien id).
-- name: GarderDerniersAbonnements :exec
DELETE FROM abonnements_push WHERE abonnements_push.membre_id = sqlc.arg(membre) AND abonnements_push.id NOT IN (
  SELECT r.id FROM abonnements_push r WHERE r.membre_id = sqlc.arg(membre) ORDER BY r.cree_le DESC, r.id DESC LIMIT sqlc.arg(garder)
);
