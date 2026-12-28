# Architecture

One Go binary with the web app inside, and Postgres. Each game server is a container that Respawn creates through Docker's API.

```text
cmd/respawn        the commands: serve, user, healthcheck, version
internal/config    settings from the environment, all checked at start
internal/server    HTTP: routes, sign-in, sessions, the console stream, the web app's files
internal/games     what a server is and what can be done to it; Minecraft's own details
internal/docker    the few things Respawn asks of Docker
internal/store     Postgres: queries and migrations
internal/auth      passwords, tokens, the limit of failed sign-ins, OpenID Connect
web                the web app (React, TypeScript, Vite), embedded by embed.go
```

`server` calls `games`, and `games` calls `docker` and `store`. Nothing goes the other way.

## Why it is like this

- **Docker says what state a server is in; the database never does.** A state kept in two places ends up wrong after a crash or a restart of the machine.
- **The container is made again on every start**, from the settings in the database. The world is in a volume, so changing the memory or the version is changing a row and starting again.
- **A container is called `respawn-minecraft-<server>-<id>`**, so it is easy to tell apart in `docker ps`. A renamed server gets its new name at the next start. The label `respawn.server` marks them all.
- **Long work runs in the background.** Starting can mean a download of several hundred megabytes. The API answers `202`, and the panel asks for the state until it is done. Only one such task runs per server; a second one is refused.
- **Commands go through `docker exec rcon-cli`**, so the remote console is never on a network.
- **A backup asks the game to write everything down and stop saving**, copies the volume, and turns saving on again whatever happened. People can keep playing.
- **A restore fills a new volume and then switches to it.** If it fails halfway, the old world has not been touched. A backup of the world as it was is made first.
- **Everyone who signs in is an admin.** There are no roles to get wrong, and that is why single sign-on requires a group.

## Starting a server

1. `POST /api/servers/:id/start` marks the task and answers `202`.
2. In the background: download the image for that version's Java, make the network and the container (`minecraftSpec`), start it.
3. The image downloads Paper or Fabric and the mods, writes the whitelist from what Respawn passes, and starts the game.
4. The image's own health check turns the state from `starting` into `running`.

## Adding another game

`internal/games/minecraft.go` turns a server into a container, and `catalog.go` knows its versions. Another game needs its own of both, a column that says which game a server is, and its own way to list players and to save before a backup.
