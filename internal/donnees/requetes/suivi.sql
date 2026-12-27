-- Suivi : echeances et carnet (vehicules, animaux, prestataires).

-- name: EcheancesObjet :many
SELECT * FROM echeances WHERE famille_id = ? AND module = ? AND objet_id = ? ORDER BY jour;

-- name: EcheancesPeriode :many
SELECT * FROM echeances WHERE famille_id = ? AND module = ? AND jour >= sqlc.arg(du) AND jour < sqlc.arg(au) ORDER BY jour;

-- La premiere echeance de chaque objet d'un module (alertes des listes) :
-- avec min(), SQLite prend le libelle de la meme ligne. sauf : un libelle
-- a ne pas compter (vide : tous comptent).
-- name: PremieresEcheancesModule :many
SELECT objet_id, libelle, CAST(min(jour) AS TEXT) AS jour FROM echeances
WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND libelle <> sqlc.arg(sauf) GROUP BY objet_id;

-- name: CompterEcheancesObjet :one
SELECT count(*) FROM echeances WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- name: EcheanceParID :one
SELECT * FROM echeances WHERE id = ? AND famille_id = ?;

-- name: CreerEcheance :one
INSERT INTO echeances (famille_id, module, objet_id, libelle, jour, repetition_mois, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- La meme echeance ajoutee a l'instant (double envoi).
-- name: EcheanceIdentiqueRecente :one
SELECT count(*) FROM echeances
WHERE famille_id = ? AND module = ? AND objet_id = ? AND libelle = ? AND jour = ? AND repetition_mois = ? AND cree_le >= ?;

-- name: SupprimerEcheance :exec
DELETE FROM echeances WHERE id = ? AND famille_id = ?;

-- name: SupprimerSuiviObjet :exec
DELETE FROM echeances WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- name: CarnetObjet :many
SELECT * FROM carnet WHERE famille_id = ? AND module = ? AND objet_id = ? ORDER BY jour DESC, id DESC LIMIT 100;

-- Totaux sur tout le carnet (la liste, elle, s'arrete a 100 lignes).
-- name: TotauxCarnetObjet :one
SELECT CAST(coalesce(sum(montant), 0) AS INTEGER) AS total,
  CAST(coalesce(sum(CASE WHEN jour >= sqlc.arg(debut_annee) AND jour < sqlc.arg(fin_annee) THEN montant ELSE 0 END), 0) AS INTEGER) AS annee
FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id);

-- name: CompterCarnetObjet :one
SELECT count(*) FROM carnet WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- Meme ligne ecrite a l'instant par la meme personne (double envoi).
-- name: CarnetIdentiqueRecent :one
SELECT count(*) FROM carnet
WHERE famille_id = ? AND module = ? AND objet_id = ? AND jour = ? AND libelle = ? AND montant = ? AND km = ? AND note = ?
  AND cree_par = ? AND cree_le >= ?;

-- name: AjouterCarnet :one
INSERT INTO carnet (famille_id, module, objet_id, jour, libelle, montant, km, litres, carburant, note, operation_id, cree_par, cree_le, oublie)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: LigneCarnetParID :one
SELECT * FROM carnet WHERE id = ? AND famille_id = ?;

-- name: SupprimerLigneCarnet :exec
DELETE FROM carnet WHERE id = ? AND famille_id = ?;

-- name: SupprimerCarnetObjet :exec
DELETE FROM carnet WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- name: ReporterEcheanceSiJour :execrows
UPDATE echeances SET jour = sqlc.arg(nouveau) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND jour = sqlc.arg(ancien);

-- name: SupprimerEcheanceSiJour :execrows
DELETE FROM echeances WHERE id = ? AND famille_id = ? AND jour = ?;

-- name: ModifierCarnet :exec
UPDATE carnet SET jour = ?, libelle = ?, montant = ?, km = ?, litres = ?, carburant = ?, note = ?, oublie = ? WHERE id = ? AND famille_id = ?;

-- name: ModifierEcheance :exec
UPDATE echeances SET libelle = ?, jour = ?, repetition_mois = ? WHERE id = ? AND famille_id = ?;

-- Kilometrages notes au carnet (cout au kilometre).
-- name: KmCarnetObjet :one
SELECT CAST(coalesce(min(km), 0) AS INTEGER) AS mini, CAST(coalesce(max(km), 0) AS INTEGER) AS maxi
FROM carnet WHERE famille_id = ? AND module = ? AND objet_id = ? AND km > 0;

-- Echeance tenue a jour par un module (fin de garantie) : remplacee.
-- name: SupprimerEcheanceLibelle :exec
DELETE FROM echeances WHERE famille_id = ? AND module = ? AND objet_id = ? AND libelle = ?;

-- Pieces jointes (photos de tickets, factures).

-- name: AjouterPiece :one
INSERT INTO pieces (famille_id, carnet_id, fichier, taille, cree_par, cree_le) VALUES (?, ?, ?, ?, ?, ?) RETURNING *;

-- name: PieceParID :one
SELECT * FROM pieces WHERE id = ? AND famille_id = ?;

-- name: PiecesObjet :many
SELECT pieces.* FROM pieces JOIN carnet ON carnet.id = pieces.carnet_id
WHERE carnet.famille_id = ? AND carnet.module = ? AND carnet.objet_id = ? ORDER BY pieces.id;

-- name: PiecesLigne :many
SELECT * FROM pieces WHERE carnet_id = ? AND famille_id = ?;

-- name: CompterPiecesLigne :one
SELECT count(*) FROM pieces WHERE carnet_id = ?;

-- name: CompterPiecesFamille :one
SELECT count(*) FROM pieces WHERE famille_id = ?;

-- name: SupprimerPiece :exec
DELETE FROM pieces WHERE id = ? AND famille_id = ?;

-- Doublon a l'import (Fuelio) : meme jour, libelle, montant et kilometrage.
-- name: CarnetExiste :one
SELECT count(*) FROM carnet
WHERE famille_id = ? AND module = ? AND objet_id = ? AND jour = ? AND libelle = ? AND montant = ? AND km = ?;

-- Import Fuelio : un plein deja repris sous l'autre libelle (complet ou
-- partiel) est corrige, pas ajoute une seconde fois.
-- name: RenommerPleinImporte :execrows
UPDATE carnet SET libelle = sqlc.arg(nouveau)
WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id) AND jour = sqlc.arg(jour)
  AND libelle = sqlc.arg(ancien) AND montant = sqlc.arg(montant) AND km = sqlc.arg(km) AND litres = sqlc.arg(litres);

-- Reprise Fuelio d'avant la colonne oublie : la marque est ajoutee au plein deja la.
-- name: MarquerPleinOublie :exec
UPDATE carnet SET oublie = 1
WHERE famille_id = ? AND module = ? AND objet_id = ? AND jour = ? AND libelle = ? AND montant = ? AND km = ? AND litres = ?;

-- Lignes de Fuelio deja reprises pour ce vehicule (leur identifiant).
-- name: FuelioLignes :many
SELECT f.cle FROM fuelio_lignes f JOIN vehicules v ON v.id = f.vehicule_id WHERE f.vehicule_id = ? AND v.famille_id = ?;

-- name: NoterFuelioLigne :exec
INSERT OR IGNORE INTO fuelio_lignes (vehicule_id, cle)
SELECT v.id, CAST(sqlc.arg(cle) AS TEXT) FROM vehicules v WHERE v.id = sqlc.arg(vehicule_id) AND v.famille_id = sqlc.arg(famille_id);

-- Vehicules : les pleins (lignes avec des litres) a part de l'entretien.

-- name: EntretienObjet :many
SELECT * FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND litres = 0 ORDER BY jour DESC, id DESC LIMIT 100;

-- Les pleins du plus recent au plus ancien, par pages (decalage, nombre).
-- name: PleinsListeObjet :many
SELECT * FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND litres > 0 ORDER BY jour DESC, km DESC, id DESC LIMIT sqlc.arg(nombre) OFFSET sqlc.arg(decalage);

-- Pleins d'une periode (du, au : AAAA-MM-JJ ; '0000' et '9999' : tout), dans l'ordre.
-- name: PleinsPeriodeObjet :many
SELECT id, jour, libelle, km, litres, montant, oublie FROM carnet
WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND litres > 0 AND jour >= sqlc.arg(du) AND jour <= sqlc.arg(au) ORDER BY jour, km, id;

-- Depenses par mois : carburant (pleins) et entretien (le reste).
-- name: DepensesMoisObjet :many
SELECT CAST(substr(jour, 1, 7) AS TEXT) AS mois,
  CAST(coalesce(sum(CASE WHEN litres > 0 THEN montant ELSE 0 END), 0) AS INTEGER) AS carburant,
  CAST(coalesce(sum(CASE WHEN litres = 0 THEN montant ELSE 0 END), 0) AS INTEGER) AS entretien
FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND jour >= sqlc.arg(du) AND jour <= sqlc.arg(au) GROUP BY mois ORDER BY mois;

-- Kilometrage le plus haut note chaque mois, jusqu'a " au ". Le mois ou
-- commence la periode est en deux lignes : avant " du " (dedans = 0, le
-- point de depart) et depuis (dedans = 1).
-- name: KmMoisObjet :many
SELECT CAST(substr(jour, 1, 7) AS TEXT) AS mois, CAST(jour >= sqlc.arg(du) AS INTEGER) AS dedans, CAST(max(km) AS INTEGER) AS km
FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND km > 0 AND jour <= sqlc.arg(au) GROUP BY mois, dedans ORDER BY mois, dedans;

-- Nombre de lignes et depenses de l'annee, pleins et entretien a part.
-- name: TotauxPleinsEntretien :one
SELECT CAST(count(CASE WHEN litres > 0 THEN 1 END) AS INTEGER) AS pleins,
  CAST(count(CASE WHEN litres = 0 THEN 1 END) AS INTEGER) AS entretiens,
  CAST(coalesce(sum(CASE WHEN litres > 0 AND jour >= sqlc.arg(debut_annee) AND jour < sqlc.arg(fin_annee) THEN montant ELSE 0 END), 0) AS INTEGER) AS carburant_annee,
  CAST(coalesce(sum(CASE WHEN litres = 0 AND jour >= sqlc.arg(debut_annee) AND jour < sqlc.arg(fin_annee) THEN montant ELSE 0 END), 0) AS INTEGER) AS entretien_annee
FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id);

-- Carburant du dernier plein (propose pour le suivant).
-- name: DernierCarburant :one
SELECT carburant FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND litres > 0 AND carburant != '' ORDER BY jour DESC, id DESC LIMIT 1;

-- Notes des derniers pleins (les stations proposees pour le suivant).
-- name: NotesPleinsRecents :many
SELECT note FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id)
  AND litres > 0 AND note != '' ORDER BY jour DESC, id DESC LIMIT 30;

-- Le vehicule du dernier plein note (raccourci Ajouter un plein).
-- name: DernierObjetPlein :one
SELECT objet_id FROM carnet WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND litres > 0
ORDER BY cree_le DESC, id DESC LIMIT 1;

-- Premier jour du carnet (annees proposees pour les graphiques).
-- name: PremierJourObjet :one
SELECT CAST(coalesce(min(jour), '') AS TEXT) FROM carnet
WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module) AND objet_id = sqlc.arg(objet_id);

-- Lignes avec un cout qui ne sont pas encore au budget.
-- name: CarnetSansBudget :many
SELECT * FROM carnet
WHERE famille_id = ? AND module = ? AND objet_id = ? AND montant > 0 AND operation_id IS NULL
ORDER BY jour, id;

-- Lignes deja au budget, avec le budget de leur depense (0 : commun).
-- name: CarnetAuBudget :many
SELECT c.id, o.id AS operation_id, o.perso_de, o.cree_par FROM carnet c JOIN operations o ON o.id = c.operation_id
WHERE c.famille_id = ? AND c.module = ? AND c.objet_id = ?;

-- name: LierCarnetOperation :exec
UPDATE carnet SET operation_id = ? WHERE id = ? AND famille_id = ?;
