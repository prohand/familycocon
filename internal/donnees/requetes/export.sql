-- Export complet d'une famille (Ma famille > Exporter) : toutes ses donnees,
-- sans aucun secret (ni mot de passe, ni code PIN, ni cle, ni session).

-- Les anciens membres aussi (actif = 0) : leurs notes, depenses et taches citent leur numero.
-- name: ExportMembres :many
SELECT id, nom, role, couleur, naissance, cree_le, actif FROM membres WHERE famille_id = ? ORDER BY id;

-- name: ExportListes :many
SELECT * FROM listes WHERE famille_id = ?;

-- name: ExportProduitsConnus :many
SELECT * FROM produits_connus WHERE famille_id = ?;

-- Taches : sans les taches privees des autres membres.
-- name: ExportTaches :many
SELECT * FROM taches WHERE famille_id = sqlc.arg(famille_id) AND (privee = 0 OR cree_par = sqlc.arg(membre));

-- name: ExportCategoriesTaches :many
SELECT * FROM categories_taches WHERE famille_id = sqlc.arg(famille_id) AND perso_de IN (0, sqlc.arg(membre));

-- name: ExportEvenements :many
SELECT * FROM evenements WHERE famille_id = ?;

-- name: ExportRepas :many
SELECT * FROM repas WHERE famille_id = ?;

-- name: ExportRecettes :many
SELECT * FROM recettes WHERE famille_id = ?;

-- Budget, abonnements, projets : le commun et ce qui est a ce membre
-- (le budget perso des autres n'y est pas).
-- name: ExportOperations :many
SELECT * FROM operations WHERE famille_id = ? AND perso_de IN (0, sqlc.arg(membre));

-- name: ExportRecurrences :many
SELECT * FROM recurrences WHERE famille_id = ? AND perso_de IN (0, sqlc.arg(membre));

-- name: ExportAbonnements :many
SELECT a.* FROM abonnements a JOIN recurrences r ON r.id = a.recurrence_id
WHERE a.famille_id = ? AND r.perso_de IN (0, sqlc.arg(membre));

-- name: ExportBudgetPlafonds :many
SELECT * FROM budget_plafonds WHERE famille_id = ? AND perso_de IN (0, sqlc.arg(membre));

-- name: ExportMissions :many
SELECT * FROM missions WHERE famille_id = ?;

-- name: ExportRecompenses :many
SELECT * FROM recompenses WHERE famille_id = ?;

-- name: ExportEtoilesBonus :many
SELECT * FROM etoiles_bonus WHERE famille_id = ?;

-- name: ExportContacts :many
SELECT * FROM contacts WHERE famille_id = ?;

-- name: ExportCartes :many
SELECT * FROM cartes WHERE famille_id = ?;

-- name: ExportEcheances :many
SELECT * FROM echeances WHERE famille_id = ?;

-- name: ExportCarnet :many
SELECT * FROM carnet c WHERE c.famille_id = sqlc.arg(famille_id) AND NOT (c.module = 'projets' AND c.objet_id IN
  (SELECT p.id FROM projets p WHERE p.famille_id = sqlc.arg(famille_id) AND p.perso_de NOT IN (0, sqlc.arg(membre))));

-- name: ExportVehicules :many
SELECT * FROM vehicules WHERE famille_id = ?;

-- name: ExportAnimaux :many
SELECT * FROM animaux WHERE famille_id = ?;

-- name: ExportProjets :many
SELECT * FROM projets WHERE famille_id = ? AND perso_de IN (0, sqlc.arg(membre));

-- name: ExportProjetEtapes :many
SELECT e.* FROM projet_etapes e JOIN projets p ON p.id = e.projet_id
WHERE e.famille_id = ? AND p.perso_de IN (0, sqlc.arg(membre));

-- name: ExportVersements :many
SELECT v.* FROM projet_versements v JOIN projets p ON p.id = v.projet_id
WHERE v.famille_id = ? AND p.perso_de IN (0, sqlc.arg(membre));

-- name: ExportProduits :many
SELECT produits.* FROM produits JOIN listes ON listes.id = produits.liste_id WHERE listes.famille_id = ?;

-- Sans les taches privees des autres membres.
-- name: ExportTachesFaites :many
SELECT taches_faites.* FROM taches_faites JOIN taches ON taches.id = taches_faites.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND (taches.privee = 0 OR taches.cree_par = sqlc.arg(membre));

-- name: ExportEvenementsMembres :many
SELECT evenements_membres.* FROM evenements_membres JOIN evenements ON evenements.id = evenements_membres.evenement_id
WHERE evenements.famille_id = ?;

-- name: ExportEvenementsContacts :many
SELECT evenements_contacts.* FROM evenements_contacts JOIN evenements ON evenements.id = evenements_contacts.evenement_id
WHERE evenements.famille_id = ?;

-- name: ExportMissionsFaites :many
SELECT missions_faites.* FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id WHERE missions.famille_id = ?;

-- name: ExportEchanges :many
SELECT echanges.* FROM echanges JOIN recompenses ON recompenses.id = echanges.recompense_id WHERE recompenses.famille_id = ?;

-- Notes : les notes partagees et les notes privees de celui qui exporte.
-- name: ExportCategoriesNotes :many
SELECT * FROM categories_notes WHERE famille_id = ?;

-- name: ExportNotes :many
SELECT * FROM notes WHERE famille_id = ? AND (privee = 0 OR auteur_id = ?);

-- name: ExportUrgence :many
SELECT * FROM urgence WHERE famille_id = ?;

-- name: ExportUrgenceSante :many
SELECT * FROM urgence_sante WHERE famille_id = ?;

-- Sous-taches : sans celles des taches privees des autres membres.
-- name: ExportTachesEtapes :many
SELECT taches_etapes.* FROM taches_etapes JOIN taches ON taches.id = taches_etapes.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND (taches.privee = 0 OR taches.cree_par = sqlc.arg(membre));

-- Habitudes : celles du membre et celles des enfants (comme a l'ecran).
-- name: ExportHabitudes :many
SELECT h.* FROM habitudes h JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND (h.membre_id = sqlc.arg(membre_id) OR m.role = 'enfant');

-- name: ExportHabitudesJours :many
SELECT j.* FROM habitudes_jours j JOIN habitudes h ON h.id = j.habitude_id JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND (h.membre_id = sqlc.arg(membre_id) OR m.role = 'enfant');

-- Modeles de taches : sans ceux, prives, des autres membres.
-- name: ExportTachesModeles :many
SELECT * FROM taches_modeles
WHERE famille_id = sqlc.arg(famille_id) AND (privee = 0 OR cree_par = sqlc.arg(membre));

-- name: ExportTachesCommentaires :many
SELECT k.* FROM taches_commentaires k JOIN taches t ON t.id = k.tache_id
WHERE t.famille_id = sqlc.arg(famille_id) AND (t.privee = 0 OR t.cree_par = sqlc.arg(membre));

-- name: ExportEvenementsFois :many
SELECT x.* FROM evenements_exceptions x JOIN evenements e ON e.id = x.evenement_id WHERE e.famille_id = ?;

-- name: ExportConducteurs :many
SELECT x.* FROM evenements_conducteurs x JOIN evenements e ON e.id = x.evenement_id WHERE e.famille_id = ?;

-- name: ExportSondagesVotes :many
SELECT v.* FROM sondages_votes v JOIN sondages_choix c ON c.id = v.choix_id JOIN sondages s ON s.id = c.sondage_id
WHERE s.famille_id = ?;

-- Anciennes regles des habitudes (memes droits que les jours).
-- name: ExportHabitudesAvant :many
SELECT v.* FROM habitudes_avant v JOIN habitudes h ON h.id = v.habitude_id JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND (h.membre_id = sqlc.arg(membre_id) OR m.role = 'enfant');

-- Tours passes : sans ceux des taches privees des autres membres.
-- name: ExportToursPasses :many
SELECT x.* FROM taches_tours_passes x JOIN taches t ON t.id = x.tache_id
WHERE t.famille_id = sqlc.arg(famille_id) AND (t.privee = 0 OR t.cree_par = sqlc.arg(membre));

-- Photos des notes et des lignes du carnet : comme les pieces jointes, sans
-- le nom du fichier sur le serveur.
-- name: ExportPhotosNotes :many
SELECT p.id, p.note_id, p.taille, p.cree_par, p.cree_le FROM photos_notes p JOIN notes n ON n.id = p.note_id
WHERE p.famille_id = sqlc.arg(famille_id) AND (n.privee = 0 OR n.auteur_id = sqlc.arg(membre));

-- name: ExportPhotosCarnet :many
SELECT p.id, p.carnet_id, p.taille, p.cree_par, p.cree_le FROM pieces p JOIN carnet c ON c.id = p.carnet_id
WHERE p.famille_id = sqlc.arg(famille_id) AND NOT (c.module = 'projets' AND c.objet_id IN
  (SELECT x.id FROM projets x WHERE x.famille_id = sqlc.arg(famille_id) AND x.perso_de NOT IN (0, sqlc.arg(membre))));
