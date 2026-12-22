-- Habitudes : ce qu'un membre veut faire regulierement pour lui (boire de
-- l'eau, lire, faire du sport). Personnelles : vues par lui seul (celles
-- d'un enfant, aussi par les parents).
CREATE TABLE habitudes (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  emoji      TEXT    NOT NULL,
  -- " jour " ou " jours:1,3,5 " (voir internal/repetition).
  repetition TEXT    NOT NULL DEFAULT 'jour',
  -- Combien de fois par jour (8 verres d'eau) ; 1 : fait ou pas.
  cible      INTEGER NOT NULL DEFAULT 1,
  -- Heure du rappel (HH:MM, heure de la famille) ; vide : aucun.
  rappel     TEXT    NOT NULL DEFAULT '',
  -- Dernier jour ou le rappel est parti (jamais deux fois le meme jour).
  rappele_le TEXT    NOT NULL DEFAULT '',
  cree_le    INTEGER NOT NULL
);
CREATE INDEX habitudes_membre ON habitudes(membre_id);
CREATE INDEX habitudes_famille ON habitudes(famille_id);
CREATE INDEX habitudes_rappel ON habitudes(rappel) WHERE rappel <> '';

-- Une ligne par jour ou quelque chose a ete fait.
CREATE TABLE habitudes_jours (
  habitude_id INTEGER NOT NULL REFERENCES habitudes(id) ON DELETE CASCADE,
  jour        TEXT    NOT NULL,
  nombre      INTEGER NOT NULL,
  PRIMARY KEY (habitude_id, jour)
) WITHOUT ROWID;

-- Les familles existantes ont le nouveau module (un parent peut l'enlever).
UPDATE familles SET modules = modules || ',habitudes' WHERE modules <> '' AND instr(modules, 'habitudes') = 0;
