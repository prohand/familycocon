-- Espace enfants : mission " pas faite ". Un parent retire des etoiles pour
-- une mission du jour que l'enfant n'a pas faite. Le retrait est une ligne
-- de etoiles_bonus (comme un retrait a la main), reliee a la mission et a sa
-- periode (occurrence) : une seule fois par periode, et la carte de la
-- mission affiche " pas faite ". La mission supprimee, le retrait reste.
ALTER TABLE etoiles_bonus ADD COLUMN mission_id INTEGER REFERENCES missions(id) ON DELETE SET NULL;
ALTER TABLE etoiles_bonus ADD COLUMN occurrence TEXT;
CREATE UNIQUE INDEX etoiles_bonus_mission ON etoiles_bonus(mission_id, occurrence) WHERE mission_id IS NOT NULL;
