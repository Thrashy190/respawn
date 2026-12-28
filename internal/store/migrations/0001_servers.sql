CREATE TABLE servers (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE CHECK (name <> ''),
    software   TEXT NOT NULL CHECK (software IN ('vanilla', 'paper', 'fabric')),
    version    TEXT NOT NULL,
    memory_mb  INTEGER NOT NULL CHECK (memory_mb >= 1024),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
