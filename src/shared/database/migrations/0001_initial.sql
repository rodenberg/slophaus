-- The schema of section 8.2 of the plan.
CREATE TABLE repository_groups (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL,
  color       TEXT NOT NULL DEFAULT '',
  position    INTEGER NOT NULL,
  pinned      INTEGER NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL
);

CREATE TABLE repositories (
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  path           TEXT NOT NULL UNIQUE,
  group_id       TEXT REFERENCES repository_groups(id) ON DELETE SET NULL,
  position       INTEGER NOT NULL,
  pinned         INTEGER NOT NULL DEFAULT 0,
  hidden         INTEGER NOT NULL DEFAULT 0,
  avatar_color   TEXT NOT NULL DEFAULT '',
  avatar_letter  TEXT NOT NULL DEFAULT '',
  trusted        INTEGER NOT NULL DEFAULT 0,
  last_opened_at TEXT,
  created_at     TEXT NOT NULL
);

CREATE TABLE tabs (
  repository_id TEXT PRIMARY KEY REFERENCES repositories(id) ON DELETE CASCADE,
  position      INTEGER NOT NULL,
  active        INTEGER NOT NULL DEFAULT 0,
  view_state    TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE repository_settings (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  key           TEXT NOT NULL,
  value         TEXT NOT NULL,
  PRIMARY KEY (repository_id, key)
);

CREATE TABLE accounts (
  id          TEXT PRIMARY KEY,
  kind        TEXT NOT NULL,
  host        TEXT NOT NULL,
  username    TEXT NOT NULL,
  label       TEXT NOT NULL DEFAULT '',
  use_for_git INTEGER NOT NULL DEFAULT 0,
  created_at  TEXT NOT NULL
);

CREATE TABLE commit_messages (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  message       TEXT NOT NULL,
  used_at       TEXT NOT NULL
);

CREATE TABLE saved_searches (
  id            TEXT PRIMARY KEY,
  repository_id TEXT REFERENCES repositories(id) ON DELETE CASCADE,
  name          TEXT NOT NULL,
  query         TEXT NOT NULL
);

CREATE TABLE subtrees (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  prefix        TEXT NOT NULL,
  url           TEXT NOT NULL,
  reference     TEXT NOT NULL,
  squash        INTEGER NOT NULL DEFAULT 1,
  PRIMARY KEY (repository_id, prefix)
);

CREATE TABLE operations (
  id            TEXT PRIMARY KEY,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL,
  title         TEXT NOT NULL,
  started_at    TEXT NOT NULL,
  finished_at   TEXT,
  result        TEXT NOT NULL DEFAULT 'running',
  message       TEXT NOT NULL DEFAULT '',
  commands      TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX operations_by_repository ON operations(repository_id, started_at DESC);

CREATE TABLE safety_entries (
  id            TEXT PRIMARY KEY,
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  operation_id  TEXT REFERENCES operations(id) ON DELETE SET NULL,
  kind          TEXT NOT NULL,
  name          TEXT NOT NULL,
  object        TEXT NOT NULL,
  created_at    TEXT NOT NULL,
  expires_at    TEXT NOT NULL
);

CREATE TABLE action_file_approvals (
  repository_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  content_hash  TEXT NOT NULL,
  approved_at   TEXT NOT NULL,
  PRIMARY KEY (repository_id, content_hash)
);

CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
