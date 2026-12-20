-- Journal « Ce qui s'est passé » : les nouvelles de la famille (les memes
-- textes que les notifications), gardees 7 jours. pour : destinataires
-- (",3,5," ; '' : toute la famille), comme la notification.
CREATE TABLE journal (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  module     TEXT    NOT NULL,
  texte      TEXT    NOT NULL,
  url        TEXT    NOT NULL DEFAULT '',
  pour       TEXT    NOT NULL DEFAULT '',
  le         INTEGER NOT NULL
);
CREATE INDEX journal_famille ON journal(famille_id, le);
