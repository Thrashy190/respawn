# Configuration

Settings are environment variables. With Docker Compose they go in `.env`, next to `docker-compose.yml`; run `docker compose up -d` after changing one. A wrong value stops Respawn at start, and the log names every one that is wrong.

## Docker Compose

| Variable | Default | What it does |
|---|---|---|
| `POSTGRES_PASSWORD` | required | Password of Respawn's own database. Changing it later does not change it in a database that already exists |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | Docker's socket on the machine. Rootless: `/run/user/1000/docker.sock` |
| `RESPAWN_BIND` | `127.0.0.1` | Address of the machine where the panel answers |
| `RESPAWN_PORT` | `8080` | Its port |
| `RESPAWN_DB_PORT` | `5434` | Port of Postgres on this machine only, for development |
| `COMPOSE_PROFILES` | none | `playit` also runs the playit.gg agent ([deployment.md](deployment.md#playitgg)), and `router` the router ([deployment.md](deployment.md#an-address-for-each-server)). Both: `playit,router` |
| `PLAYIT_SECRET_KEY` | none | That agent's key |
| `RESPAWN_IMAGE` | `ghcr.io/thrashy190/respawn:latest` | Another image, such as `respawn:local` from `make docker` |

## The panel

| Variable | Default | What it does |
|---|---|---|
| `RESPAWN_PUBLIC_URL` | none | The address people open, without a path. With `https://` the session cookie travels only over HTTPS. Single sign-on needs it |
| `RESPAWN_TRUSTED_PROXIES` | none | Addresses or ranges of your reverse proxy. Without it, everyone behind the proxy shares one limit of failed sign-ins |
| `RESPAWN_SESSION_DAYS` | `7` | How long a sign-in lasts, 1 to 365 |

`RESPAWN_AUTH` and `RESPAWN_OIDC_*` are in [authentication.md](authentication.md).

## The game servers

| Variable | Default | What it does |
|---|---|---|
| `RESPAWN_GAME_BIND` | `127.0.0.1` | Address of the machine where they answer. `0.0.0.0` is every network the machine is on, and Docker opens the port past firewalls like ufw. It counts from each server's next start |
| `RESPAWN_PORTS` | `25565-25574` | One port for each server, so this is also how many there can be |
| `RESPAWN_MAX_MEMORY_MB` | `8192` | The most one server may ask for. Its container may use a little more: 1 GB with Minecraft Java, 256 MB with Bedrock |
| `RESPAWN_BACKUP_HOURS` | `24` | How often a server that is on is backed up; `0` is never |
| `RESPAWN_BACKUP_KEEP` | `7` | How many automatic backups each server keeps. The ones you make are never deleted by themselves |

## An address for each server

| Variable | Default | What it does |
|---|---|---|
| `RESPAWN_DOMAIN` | none | Every Minecraft Java server gets the address `<its name>.<this>`. See [deployment.md](deployment.md#an-address-for-each-server) |
| `RESPAWN_JOIN_PORT` | `25565` | The port players reach from outside. With another one than `25565`, the address the panel shows includes it |
| `RESPAWN_JOIN_SRV` | `false` | `true` when a DNS record (SRV) tells that port: the panel then leaves it out for the versions that can use it, 26.4 or later |
| `RESPAWN_ROUTER_ADDR` | `127.0.0.1:25500` | Where the router listens. It cannot be a port of `RESPAWN_PORTS` |

When each server turns off, and whether its players can turn it on, are in its own settings on the panel.

## Events

Respawn can tell another system what happens to the servers, so that you hear about it: one that notifies, such as [Lodestar](https://github.com/Thrashy190/lodestar), an n8n webhook, or a script of your own. Without an address it sends nothing.

| Variable | Default | What it does |
|---|---|---|
| `RESPAWN_EVENTS_URL` | none | Where to send them, with a `POST` |
| `RESPAWN_EVENTS_TOKEN` | none | Sent as `Authorization: Bearer <token>`, if the other system wants one |

```json
{
  "batch": "the same when a request is sent again",
  "events": [
    {
      "type": "activity",
      "name": "server.started",
      "message": "Survival started: ana",
      "actor": "ana",
      "target": "Survival",
      "at": "2026-01-31T12:00:00Z"
    }
  ]
}
```

| `name` | `type` | When |
|---|---|---|
| `server.started`, `server.stopped` | `activity` | Someone turned it on or off. `actor` is an account, a player who wanted to join, or Respawn when nobody was playing |
| `server.crashed` | `error` | It closed by itself. Docker starts it again; `fields.times` is how many times since the last look, half a minute before |
| `server.unhealthy` | `error` | It is on but does not answer players |
| `server.start_failed`, `server.stop_failed`, `server.backup_failed`, `server.restore_failed`, `server.delete_failed` | `error` | What was asked for did not work |

Errors carry a `fingerprint`, the server's id, to tell apart the same error on two servers. Any `2xx` answer is fine. Respawn tries again for about a minute when there is no answer; after that those events are lost, and its log says so.

## Without Compose

The binary reads the same variables, plus `DATABASE_URL` (required), `DOCKER_HOST`, `RESPAWN_ADDR` (default `127.0.0.1:8080`) and `RESPAWN_DATA_DIR` (default `data`), where backups go. `RESPAWN_ROUTES_FILE` (default `routes.json` there) is what the panel writes for `respawn router`, and `RESPAWN_PANEL_URL` (default `http://127.0.0.1:8080`) is where the router asks the panel to turn a server on. Compose sets both.
