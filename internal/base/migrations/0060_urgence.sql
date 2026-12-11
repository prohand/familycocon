-- Fiche urgence / baby-sitter : une par famille, lisible par tous les
-- membres, modifiee par un parent. Les numeros nationaux (15, 17, 18, 112,
-- 114) sont ecrits dans la page, pas en base.
CREATE TABLE urgence (
  famille_id  INTEGER PRIMARY KEY REFERENCES familles(id) ON DELETE CASCADE,
  adresse     TEXT    NOT NULL DEFAULT '', -- du domicile, a donner aux secours
  joindre     TEXT    NOT NULL DEFAULT '', -- pour joindre les parents
  medecin     TEXT    NOT NULL DEFAULT '',
  medecin_tel TEXT    NOT NULL DEFAULT '',
  ecole       TEXT    NOT NULL DEFAULT '',
  ecole_tel   TEXT    NOT NULL DEFAULT '',
  antipoison  TEXT    NOT NULL DEFAULT '', -- centre antipoison de la region
  consignes   TEXT    NOT NULL DEFAULT '',
  modifie_le  INTEGER NOT NULL DEFAULT 0,
  modifie_par INTEGER REFERENCES membres(id) ON DELETE SET NULL
);

-- Sante d'un enfant (allergies, traitement...). Effacee quand il quitte
-- la famille (voir urgence.Brancher, AjouterDepart).
CREATE TABLE urgence_sante (
  membre_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  sante      TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX urgence_sante_famille ON urgence_sante(famille_id);
