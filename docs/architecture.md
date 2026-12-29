# Architecture

One Go binary with the web app inside, and Postgres. Each game server is a container that Respawn creates through Docker's API.

```text
cmd/respawn        the commands: serve, user, healthcheck, version
internal/config    settings from the environment, all checked at start
internal/server    HTTP: routes, sign-in, sessions, the console stream, the web app's files
internal/games     what a server is and what can be done to it, whatever the game
  minecraft        Minecraft: Java and Bedrock, their versions, players and mods
  minecraft/router sends players to the server whose address they typed
internal/docker    the few things Respawn asks of Docker
internal/events    tells another system what happens, if one is set up
internal/store     Postgres: queries and migrations
internal/auth      passwords, tokens, the limit of failed sign-ins, OpenID Connect
web                the web app (React, TypeScript, Vite), embedded by embed.go
```

`server` calls `games`, and `games` calls `docker` and `store`. Nothing goes the other way. `games` does not know any game by name: `cmd/respawn` hands it the list.

## Why it is like this

- **Docker says what state a server is in; the database never does.** A state kept in two places ends up wrong after a crash or a restart of the machine.
- **The container is made again on every start**, from the settings in the database. The world is in a volume, so changing the memory or the version is changing a row and starting again.
- **A container is called `respawn-<game>-<server>-<id>`**, so it is easy to tell apart in `docker ps`. A renamed server gets its new name at the next start. The label `respawn.server` marks them all.
- **Long work runs in the background.** Starting can mean a download of several hundred megabytes. The API answers `202`, and the panel asks for the state until it is done. Only one such task runs per server; a second one is refused.
- **Commands go through `docker exec`**, so no remote console is ever on a network.
- **The router runs apart from the panel**, because it is what strangers talk to. It reads one file, which the panel writes after each change, and has neither Docker nor the database. Players stay connected while the panel is updated.
- **Waking a server is a question to the panel.** When a server is off, the router sends the address and the player's name to `POST /api/wake`, and the panel starts it if that name is on its list. Nobody has proved who they are by then, so starting the server is all it does.
- **A server that does not say who is playing counts as in use**, so a failure to ask never turns one off with people in it. How long each has been empty is only in memory: after an update of the panel the count starts again.
- **A backup asks the game to write everything down and stop saving**, copies the volume, and turns saving on again whatever happened. People can keep playing.
- **A restore fills a new volume and then switches to it.** If it fails halfway, the old world has not been touched. A backup of the world as it was is made first.
- **Everyone who signs in is an admin.** There are no roles to get wrong, and that is why single sign-on requires a group.

## Starting a server

1. `POST /api/servers/:id/start` marks the task and answers `202`.
2. In the background: download the image for that version's Java, make the network and the container (each edition's `Container`), start it.
3. The image downloads Paper or Fabric and the mods, writes the whitelist from what Respawn passes, and starts the game.
4. The image's own health check turns the state from `starting` into `running`.

## Adding another game

`internal/games/game.go` has what a game must know how to do. `internal/games/minecraft` is the example: `java.go` and `bedrock.go` are its two editions.

1. Make a package `internal/games/<game>` with a type that has the methods of `games.Edition`: which versions there are, which container runs it, how to let a player in, how to send a command, and how to make the game save before a backup.
2. If it takes mods, add the methods of `games.Modder` to the same type.
3. Return it from a function like `minecraft.Game()`, and add that to the list in `cmd/respawn/main.go`.

There is nothing to change in the database or the web app. The panel asks `GET /api/games` for the games and draws their sections, their form and their tabs from `Traits`. What a player can choose when making a server, like the seed, is an `Option`: it is kept in the `options` column and comes back to `Container`.
