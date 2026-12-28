-- Mods (Fabric) and plugins (Paper) from Modrinth, downloaded when the server starts.
CREATE TABLE mods (
    server_id  UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    slug       TEXT NOT NULL,
    title      TEXT NOT NULL,
    -- Players need it in their game too
    on_client  BOOLEAN NOT NULL,
    PRIMARY KEY (server_id, project_id)
);
