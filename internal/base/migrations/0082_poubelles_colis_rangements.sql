-- Poubelles, colis attendus, ou c'est range, papiers a rendre a l'ecole,
-- lien de la baby-sitter.

-- Un bac et son jour de collecte. jour : 1 lundi ... 7 dimanche.
-- rythme : semaine, paire, impaire (numero de semaine), quinzaine (une
-- semaine sur deux depuis " depuis "), mois1 a mois4, mois5 (le dernier).
-- ferie : vide (comme d'habitude), lendemain, semaine (tout est decale d'un
-- jour apres le ferie), annulee.
CREATE TABLE poubelles (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  emoji      TEXT    NOT NULL,
  jour       INTEGER NOT NULL,
  rythme     TEXT    NOT NULL,
  depuis     TEXT    NOT NULL DEFAULT '',
  ferie      TEXT    NOT NULL DEFAULT '',
  rappel     INTEGER NOT NULL DEFAULT 19, -- heure, la veille ; 0 : aucun
  membre_id  INTEGER REFERENCES membres(id) ON DELETE SET NULL, -- prevenu ; vide : les parents
  rappele    TEXT    NOT NULL DEFAULT '', -- derniere collecte rappelee
  cree_le    INTEGER NOT NULL
);
CREATE INDEX poubelles_famille ON poubelles(famille_id);
CREATE INDEX poubelles_membre ON poubelles(membre_id);
-- Bac sorti pour la collecte de ce jour.
CREATE TABLE poubelles_sorties (
  poubelle_id INTEGER NOT NULL REFERENCES poubelles(id) ON DELETE CASCADE,
  jour        TEXT    NOT NULL,
  membre_id   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  PRIMARY KEY (poubelle_id, jour)
) WITHOUT ROWID;
CREATE INDEX poubelles_sorties_membre ON poubelles_sorties(membre_id);

-- Colis attendus.
CREATE TABLE colis (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  quoi       TEXT    NOT NULL,
  de         TEXT    NOT NULL DEFAULT '', -- le magasin
  lieu       TEXT    NOT NULL DEFAULT '', -- ou le retirer ; vide : a la maison
  prevu      TEXT    NOT NULL DEFAULT '',
  limite     TEXT    NOT NULL DEFAULT '', -- dernier jour pour le retirer
  code       TEXT    NOT NULL DEFAULT '', -- code de retrait
  lien       TEXT    NOT NULL DEFAULT '', -- page de suivi
  arrive     INTEGER NOT NULL DEFAULT 0, -- 1 : il attend au point relais
  prive      INTEGER NOT NULL DEFAULT 0, -- 1 : cadeau, vu seulement par qui l'a note
  recu_le    TEXT    NOT NULL DEFAULT '',
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX colis_famille ON colis(famille_id, recu_le);
CREATE INDEX colis_cree_par ON colis(cree_par);

-- Ou c'est range.
CREATE TABLE rangements (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  quoi       TEXT    NOT NULL,
  lieu       TEXT    NOT NULL,
  note       TEXT    NOT NULL DEFAULT '',
  parents    INTEGER NOT NULL DEFAULT 0, -- 1 : cache aux enfants
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  modifie_le INTEGER NOT NULL
);
CREATE INDEX rangements_famille ON rangements(famille_id, lieu);
CREATE INDEX rangements_cree_par ON rangements(cree_par);

-- Papiers a rendre a l'ecole.
CREATE TABLE ecole_papiers (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  quoi       TEXT    NOT NULL,
  jour       TEXT    NOT NULL, -- a rendre au plus tard
  rendu_le   INTEGER NOT NULL DEFAULT 0,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX ecole_papiers_famille ON ecole_papiers(famille_id, jour);
CREATE INDEX ecole_papiers_membre ON ecole_papiers(membre_id);

-- Lien secret de la baby-sitter : seule son empreinte est gardee.
CREATE TABLE soirees (
  id          INTEGER PRIMARY KEY,
  famille_id  INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  empreinte   BLOB    NOT NULL UNIQUE,
  nom         TEXT    NOT NULL,
  consignes   TEXT    NOT NULL DEFAULT '',
  wifi        INTEGER NOT NULL DEFAULT 0,
  programme   INTEGER NOT NULL DEFAULT 0,
  medicaments INTEGER NOT NULL DEFAULT 0,
  expire_le   INTEGER NOT NULL,
  ouvert_le   INTEGER NOT NULL DEFAULT 0,
  cree_par    INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  cree_le     INTEGER NOT NULL
);
CREATE INDEX soirees_famille ON soirees(famille_id);
CREATE INDEX soirees_cree_par ON soirees(cree_par);

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',poubelles' WHERE modules <> '' AND instr(',' || modules || ',', ',poubelles,') = 0;
UPDATE familles SET modules = modules || ',colis' WHERE modules <> '' AND instr(',' || modules || ',', ',colis,') = 0;
UPDATE familles SET modules = modules || ',rangements' WHERE modules <> '' AND instr(',' || modules || ',', ',rangements,') = 0;
