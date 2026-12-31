-- Medicaments : le jour ou le stock a ete compte (ecrit a la main, ou change
-- par une prise cochee). La date de fin part de ce jour : sans cocher les
-- prises, elle reculait d'un jour par jour. Vide : inconnu (comme aujourd'hui).
ALTER TABLE medicaments ADD COLUMN stock_le TEXT NOT NULL DEFAULT '';
UPDATE medicaments SET stock_le = date('now') WHERE stock >= 0;
