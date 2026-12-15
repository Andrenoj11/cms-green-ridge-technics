CREATE TABLE users (
  id            INTEGER PRIMARY KEY,
  email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
  name          TEXT    NOT NULL,
  password_hash TEXT    NOT NULL,
  role          TEXT    NOT NULL CHECK (role IN ('admin', 'editor')),
  active        INTEGER NOT NULL DEFAULT 1,
  created_at    TEXT    NOT NULL,
  updated_at    TEXT    NOT NULL,
  last_login_at TEXT
);

CREATE TABLE sessions (
  token_hash   BLOB    PRIMARY KEY,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at   TEXT    NOT NULL,
  expires_at   TEXT    NOT NULL,
  last_seen_at TEXT    NOT NULL,
  ip           TEXT    NOT NULL DEFAULT '',
  user_agent   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user ON sessions(user_id);

-- One row per collection item, or one row per singleton (slug '').
-- draft is the working copy; published is what the public API serves.
CREATE TABLE entries (
  id             INTEGER PRIMARY KEY,
  collection     TEXT    NOT NULL,
  slug           TEXT    NOT NULL DEFAULT '',
  position       INTEGER NOT NULL DEFAULT 0,
  draft          TEXT    NOT NULL,
  published      TEXT,
  published_slug TEXT,
  created_at     TEXT    NOT NULL,
  updated_at     TEXT    NOT NULL,
  published_at   TEXT,
  updated_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
  published_by   INTEGER REFERENCES users(id) ON DELETE SET NULL
);
CREATE UNIQUE INDEX entries_slug ON entries(collection, slug) WHERE slug <> '';
CREATE INDEX entries_collection ON entries(collection, position, id);

CREATE TABLE media (
  id         INTEGER PRIMARY KEY,
  storage_key TEXT   NOT NULL UNIQUE,
  url        TEXT    NOT NULL UNIQUE,
  filename   TEXT    NOT NULL,
  mime       TEXT    NOT NULL,
  size       INTEGER NOT NULL,
  width      INTEGER NOT NULL,
  height     INTEGER NOT NULL,
  alt        TEXT    NOT NULL DEFAULT '{}',
  created_at TEXT    NOT NULL,
  created_by INTEGER REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX media_created ON media(created_at DESC);

CREATE TABLE audit_log (
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
  user_name  TEXT    NOT NULL DEFAULT '',
  action     TEXT    NOT NULL,
  target     TEXT    NOT NULL DEFAULT '',
  detail     TEXT    NOT NULL DEFAULT '',
  created_at TEXT    NOT NULL
);
CREATE INDEX audit_created ON audit_log(id DESC);
