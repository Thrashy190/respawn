-- Who may play on each server. Players have no account in Respawn: Mojang says who they are.
CREATE TABLE players (
    server_id UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    uuid      UUID NOT NULL,
    name      TEXT NOT NULL,
    -- op may use every command inside the game
    op        BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (server_id, uuid)
);

-- The files are in RESPAWN_DATA_DIR/backups/<server>/<id>.tar.gz
CREATE TABLE backups (
    id         UUID PRIMARY KEY,
    server_id  UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    version    TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    automatic  BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX backups_server ON backups (server_id, created_at DESC);
