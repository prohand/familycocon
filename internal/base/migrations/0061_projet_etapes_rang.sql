-- Ordre des etapes d'un projet choisi a la main (glisser-deposer) : 0 pour
-- toutes au depart (ordre d'avant : date, puis creation).
ALTER TABLE projet_etapes ADD COLUMN rang INTEGER NOT NULL DEFAULT 0;
