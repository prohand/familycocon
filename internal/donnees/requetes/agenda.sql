-- Agenda.

-- name: EvenementsPeriode :many
SELECT * FROM evenements
WHERE evenements.famille_id = sqlc.arg(famille_id) AND debut < sqlc.arg(fin_periode)
  AND (fin >= sqlc.arg(debut_periode)
       OR (repetition <> '' AND (repetition_fin = '' OR repetition_fin >= sqlc.arg(jour_min))))
  -- Vacances scolaires : a part (voir VacancesPeriode).
  AND NOT EXISTS (SELECT 1 FROM agenda_abonnements a WHERE a.id = evenements.abonnement_id AND a.genre = 'vacances')
ORDER BY debut;

-- Vacances scolaires (agenda externe de genre " vacances ").
-- name: VacancesPeriode :many
SELECT e.titre, e.debut, e.fin FROM evenements e
JOIN agenda_abonnements a ON a.id = e.abonnement_id
WHERE a.famille_id = sqlc.arg(famille_id) AND a.genre = 'vacances'
  AND e.debut < sqlc.arg(fin_periode) AND e.fin >= sqlc.arg(debut_periode)
ORDER BY e.debut;

-- name: CompterEvenements :one
SELECT count(*) FROM evenements WHERE famille_id = ?;

-- name: EvenementParID :one
SELECT * FROM evenements WHERE id = ? AND famille_id = ?;

-- name: CreerEvenement :one
INSERT INTO evenements (famille_id, titre, lieu, note, debut, fin, journee, repetition, repetition_fin, rappel, rappel_avant, conducteur_id, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierEvenement :exec
UPDATE evenements SET titre = ?, lieu = ?, note = ?, debut = ?, fin = ?, journee = ?, repetition = ?, repetition_fin = ?, rappel = ?, rappel_avant = ?, conducteur_id = ?
WHERE id = ? AND famille_id = ?;

-- Un membre quitte la famille : il n'emmene plus personne.
-- name: LibererConducteur :exec
UPDATE evenements SET conducteur_id = NULL WHERE famille_id = ? AND conducteur_id = ?;

-- name: ParticipantsDeFamille :many
SELECT evenements_membres.* FROM evenements_membres
JOIN evenements ON evenements.id = evenements_membres.evenement_id
WHERE evenements.famille_id = ?;

-- Les participants des evenements affiches seulement (ids deja filtres par famille).
-- name: ParticipantsDesEvenements :many
SELECT * FROM evenements_membres WHERE evenement_id IN (sqlc.slice('evenements'));

-- Les contacts cites par les evenements affiches (ids deja filtres par famille).
-- name: ContactsDesEvenements :many
SELECT ec.evenement_id, c.id, c.nom, c.telephone
FROM evenements_contacts ec JOIN contacts c ON c.id = ec.contact_id
WHERE ec.evenement_id IN (sqlc.slice('evenements')) ORDER BY c.nom COLLATE NOCASE;

-- Liste de choix du formulaire : le strict necessaire.
-- name: ContactsChoixAgenda :many
SELECT id, nom, metier FROM contacts WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: AjouterParticipant :exec
INSERT OR IGNORE INTO evenements_membres (evenement_id, membre_id) VALUES (?, ?);

-- Les participants coches dans le formulaire ; un membre parti n'y est plus :
-- il reste, sinon l'evenement passerait pour " toute la famille ".
-- name: ViderParticipants :exec
DELETE FROM evenements_membres WHERE evenement_id = sqlc.arg(evenement_id)
  AND (CAST(sqlc.arg(partis) AS INTEGER) = 1 OR membre_id IN (SELECT m.id FROM membres m WHERE m.actif = 1));

-- Les evenements dont tous les participants ont quitte la famille : montres
-- dans l'agenda (" Ancien membre "), jamais rappeles.
-- name: EvenementsDesPartis :many
SELECT em.evenement_id FROM evenements_membres em
JOIN evenements e ON e.id = em.evenement_id JOIN membres m ON m.id = em.membre_id
WHERE e.famille_id = ? GROUP BY em.evenement_id HAVING max(m.actif) = 0;

-- Fois annulees ou modifiees des evenements lus (elles ne sont plus a
-- leur date d'origine).
-- name: ExceptionsDesEvenements :many
SELECT evenement_id, jour FROM evenements_exceptions WHERE evenement_id IN (sqlc.slice(ids));

-- name: ExceptionsEvenement :many
SELECT jour, modifiee, nouveau_debut, nouveau_fin, nouvelle_journee, nouveau_titre, nouveau_lieu
FROM evenements_exceptions WHERE evenement_id = ? ORDER BY jour;

-- Annuler une fois (meme une fois modifiee : elle devient annulee).
-- name: AjouterException :exec
INSERT INTO evenements_exceptions (evenement_id, jour) VALUES (?, ?)
ON CONFLICT (evenement_id, jour) DO UPDATE SET modifiee = 0, nouveau_debut = 0, nouveau_fin = 0,
  nouvelle_journee = 0, nouveau_titre = '', nouveau_lieu = NULL;

-- Modifier une fois seulement (date, heures, titre, lieu).
-- name: ModifierFois :exec
INSERT INTO evenements_exceptions (evenement_id, jour, modifiee, nouveau_debut, nouveau_fin, nouvelle_journee, nouveau_titre, nouveau_lieu)
VALUES (sqlc.arg(evenement_id), sqlc.arg(jour), 1, sqlc.arg(nouveau_debut), sqlc.arg(nouveau_fin), sqlc.arg(nouvelle_journee), sqlc.arg(nouveau_titre), sqlc.arg(nouveau_lieu))
ON CONFLICT (evenement_id, jour) DO UPDATE SET modifiee = 1, nouveau_debut = excluded.nouveau_debut,
  nouveau_fin = excluded.nouveau_fin, nouvelle_journee = excluded.nouvelle_journee,
  nouveau_titre = excluded.nouveau_titre, nouveau_lieu = excluded.nouveau_lieu;

-- Fois modifiees qui touchent la periode, avec leur evenement (une fois
-- deplacee peut tomber hors des dates de l'evenement).
-- name: FoisModifieesPeriode :many
SELECT sqlc.embed(evenements), x.jour, x.nouveau_debut, x.nouveau_fin, x.nouvelle_journee, x.nouveau_titre, x.nouveau_lieu
FROM evenements_exceptions x JOIN evenements ON evenements.id = x.evenement_id
WHERE evenements.famille_id = sqlc.arg(famille_id) AND evenements.repetition <> '' AND x.modifiee = 1
  AND x.nouveau_debut < sqlc.arg(fin_periode) AND x.nouveau_fin >= sqlc.arg(debut_periode)
ORDER BY x.nouveau_debut;

-- name: RetirerException :exec
DELETE FROM evenements_exceptions WHERE evenement_id = ? AND jour = ?;

-- L'evenement n'est plus repete : ses fois annulees ou modifiees partent.
-- name: EffacerExceptions :exec
DELETE FROM evenements_exceptions WHERE evenement_id = ?;

-- Rappel juste avant change : les prochains sont a refaire.
-- name: OublierRappelsEvenement :exec
DELETE FROM evenements_rappels WHERE evenement_id = ? AND debut > ?;

-- Fuseau de la famille change : les journees entieres et les evenements qui
-- reviennent sont a recaler (agenda/fuseau.go).
-- name: EvenementsARecaler :many
SELECT * FROM evenements WHERE famille_id = ? AND (journee = 1 OR repetition <> '');

-- name: EvenementARecaler :one
SELECT * FROM evenements WHERE id = ? AND famille_id = ?;

-- name: RecalerEvenement :exec
UPDATE evenements SET debut = ?, fin = ?, repetition = ?, repetition_fin = ? WHERE id = ?;

-- name: DeplacerFoisJournee :exec
UPDATE evenements_exceptions SET nouveau_debut = ?, nouveau_fin = ? WHERE evenement_id = ? AND jour = ?;

-- La date d'une fois change en deux temps (la cle attend, avec un " ~ "
-- devant) : le 5 devient le 6 meme si le 6 devient le 7.
-- name: DeplacerException :exec
UPDATE evenements_exceptions SET jour = '~' || CAST(sqlc.arg(nouveau) AS TEXT) WHERE evenement_id = sqlc.arg(evenement_id) AND jour = sqlc.arg(jour);

-- name: PoserExceptions :exec
UPDATE evenements_exceptions SET jour = substr(jour, 2) WHERE evenement_id = ? AND substr(jour, 1, 1) = '~';

-- name: DeplacerConducteurFois :exec
UPDATE evenements_conducteurs SET jour = '~' || CAST(sqlc.arg(nouveau) AS TEXT) WHERE evenement_id = sqlc.arg(evenement_id) AND jour = sqlc.arg(jour);

-- name: PoserConducteursFois :exec
UPDATE evenements_conducteurs SET jour = substr(jour, 2) WHERE evenement_id = ? AND substr(jour, 1, 1) = '~';

-- Rappel juste avant (15 min, 1 h, la veille a 18 h).

-- Familles qui ont au moins un evenement avec un rappel juste avant.
-- name: FamillesRappelAvant :many
SELECT id, fuseau, modules FROM familles
WHERE EXISTS (SELECT 1 FROM evenements WHERE evenements.famille_id = familles.id AND evenements.rappel_avant <> '')
ORDER BY id;

-- Comme EvenementsPeriode, ceux qui ont un rappel juste avant seulement.
-- name: EvenementsRappelAvant :many
SELECT * FROM evenements
WHERE famille_id = sqlc.arg(famille_id) AND rappel_avant <> '' AND debut < sqlc.arg(fin_periode)
  AND (fin >= sqlc.arg(debut_periode)
       OR (repetition <> '' AND (repetition_fin = '' OR repetition_fin >= sqlc.arg(jour_min))))
ORDER BY debut;

-- 0 ligne : rappel deja envoye pour cette fois.
-- name: MarquerRappelAvant :execrows
INSERT INTO evenements_rappels (evenement_id, debut, envoye_le) VALUES (?, ?, ?)
ON CONFLICT (evenement_id, debut) DO NOTHING;

-- name: OublierRappelsAvant :exec
DELETE FROM evenements_rappels WHERE envoye_le < ?;

-- Lien secret de l'agenda (calendrier du telephone).

-- name: PoserIcal :exec
INSERT INTO agenda_ical (membre_id, famille_id, empreinte, cree_le) VALUES (?, ?, ?, ?)
ON CONFLICT (membre_id) DO UPDATE SET empreinte = excluded.empreinte, cree_le = excluded.cree_le, lu_le = 0;

-- name: IcalMembre :one
SELECT cree_le, lu_le FROM agenda_ical WHERE membre_id = ?;

-- Le lien d'un membre encore actif seulement.
-- name: IcalParEmpreinte :one
SELECT agenda_ical.membre_id, agenda_ical.famille_id FROM agenda_ical
JOIN membres ON membres.id = agenda_ical.membre_id AND membres.actif = 1
WHERE agenda_ical.empreinte = ?;

-- name: NoterLectureIcal :exec
UPDATE agenda_ical SET lu_le = ? WHERE membre_id = ?;

-- name: SupprimerIcal :exec
DELETE FROM agenda_ical WHERE membre_id = ?;

-- Evenement remis de la corbeille : un conducteur parti entre-temps
-- n'emmene plus personne.
-- name: OublierConducteurParti :exec
UPDATE evenements SET conducteur_id = NULL
WHERE evenements.id = sqlc.arg(id) AND evenements.famille_id = sqlc.arg(famille_id)
  AND EXISTS (SELECT 1 FROM membres m WHERE m.id = evenements.conducteur_id AND m.actif = 0);

-- Qui emmene, une seule fois (voir migration 0078).

-- name: ConducteursDesFois :many
SELECT * FROM evenements_conducteurs WHERE evenement_id IN (sqlc.slice(ids));

-- name: ConducteursFamille :many
SELECT x.* FROM evenements_conducteurs x JOIN evenements e ON e.id = x.evenement_id WHERE e.famille_id = ?;

-- name: ConducteursEvenement :many
SELECT * FROM evenements_conducteurs WHERE evenement_id = ? ORDER BY jour;

-- name: ChoisirConducteurFois :exec
INSERT INTO evenements_conducteurs (evenement_id, jour, conducteur_id) VALUES (?, ?, ?)
ON CONFLICT (evenement_id, jour) DO UPDATE SET conducteur_id = excluded.conducteur_id;

-- name: RetirerConducteurFois :exec
DELETE FROM evenements_conducteurs WHERE evenement_id = ? AND jour = ?;

-- name: EffacerConducteursFois :exec
DELETE FROM evenements_conducteurs WHERE evenement_id = ?;

-- name: LibererConducteurFois :exec
DELETE FROM evenements_conducteurs WHERE conducteur_id = ?;

-- name: OublierConducteursPartis :exec
DELETE FROM evenements_conducteurs WHERE evenement_id = ?
  AND conducteur_id IN (SELECT m.id FROM membres m WHERE m.actif = 0);

-- La serie change d'heure : une fois modifiee qui avait la meme suit.
-- name: SuivreSerie :exec
UPDATE evenements_exceptions SET nouveau_debut = ?, nouveau_fin = ?, nouvelle_journee = ? WHERE evenement_id = ? AND jour = ? AND modifiee = 1;
