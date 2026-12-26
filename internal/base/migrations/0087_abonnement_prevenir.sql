-- Rappel en plus avant un renouvellement ou une fin d'engagement :
-- nombre de jours avant ; 0 : aucun ; -1 : automatique (gros montants).
ALTER TABLE abonnements ADD COLUMN prevenir INTEGER NOT NULL DEFAULT -1;
