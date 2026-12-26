-- Heure des rappels du matin (« A venir »), au choix de la famille.
ALTER TABLE familles ADD COLUMN heure_rappels INTEGER NOT NULL DEFAULT 9;
