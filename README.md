<div align="center">

<img src="web/public/icon.svg" alt="" width="72" height="72">

# Respawn

Run game servers for your friends on your own machine, from a web page. Minecraft for now, and made so more games can be added.

[![CI](https://github.com/Thrashy190/respawn/actions/workflows/ci.yml/badge.svg)](https://github.com/Thrashy190/respawn/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Thrashy190/respawn)](https://github.com/Thrashy190/respawn/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Quick start](#quick-start) · [Configuration](docs/configuration.md) · [Deployment](docs/deployment.md) · [Signing in](docs/authentication.md) · [Architecture](docs/architecture.md) · [Contributing](CONTRIBUTING.md)

</div>

> **Status:** early and actively developed.

## What it does

- **Create servers** of Minecraft Java 1.17 or later (Paper, Fabric or the plain game) and Minecraft Bedrock, for consoles and phones. Choose the seed, and start and stop them.
- **An address for each world**, such as `survival.play.example.com`, that works as soon as you create it (Java).
- **Choose who plays.** Add people by their Minecraft name. They need no account in Respawn, and nobody else can join.
- **Servers that sleep.** An empty one saves and turns itself off after 15 minutes, or the time you choose. A Minecraft Java one turns on again when one of its players tries to join (with [the router](docs/deployment.md#an-address-for-each-server)).
- **Mods and plugins** from Modrinth, searched and added from the panel with whatever they depend on.
- **A dashboard** with who is playing, the memory and disk left, and the latest backups.
- **A live console** to read the log and send commands.
- **Backups** every day while a server is on, and whenever you ask. Download them, or go back to one with a click.
- **Sign in** with accounts kept by Respawn, or with your OpenID Connect provider (Authentik, Keycloak…).

What it does not do: Java and Bedrock players in the same world, waking a Bedrock server when someone joins, or importing a world made elsewhere. It also does not open anything to the internet: [letting players in](docs/deployment.md#letting-players-in) explains how to.

## How it fits together

```text
Admins   browser ──▶ (reverse proxy) ──▶ Respawn ──▶ Docker ──▶ one container per game server
                                            └──▶ Postgres
Players  Minecraft ──▶ (tunnel, VPN or home network) ──▶ that container
```

Players never touch the panel, and the servers keep running when the panel stops or updates.

## Quick start

You need Linux with Docker and Compose v2, and enough memory: each server takes what you give it plus up to 1 GB.

```bash
mkdir respawn && cd respawn
curl -fsSLO https://raw.githubusercontent.com/Thrashy190/respawn/main/docker-compose.yml
echo "POSTGRES_PASSWORD=$(openssl rand -hex 24)" > .env
docker compose up -d
docker compose logs respawn
```

With [rootless Docker](https://docs.docker.com/engine/security/rootless/), add its socket before `docker compose up`: `echo "DOCKER_SOCKET=/run/user/$(id -u)/docker.sock" >> .env`.

The log shows a setup code. Open <http://127.0.0.1:8080> on that machine, write the code, and make the admin account. Then create a server, start it, and add yourself under **Players**. In Minecraft on that machine, the first server's address is `127.0.0.1`.

> [!WARNING]
> Respawn controls Docker, so **whoever controls the panel controls that Docker and everything in it**. Read [SECURITY.md](SECURITY.md) before you put it on a machine with other things.

## Configuration

Settings go in `.env`, next to `docker-compose.yml`; only `POSTGRES_PASSWORD` is required. [docs/configuration.md](docs/configuration.md) explains each one, and [docs/authentication.md](docs/authentication.md) single sign-on.

## Updating

```bash
docker compose pull && docker compose up -d
```

Game servers are not interrupted.

## Troubleshooting

| What you see | Why, and what to do |
|---|---|
| `can't reach Docker` in the log | The socket is somewhere else. Set `DOCKER_SOCKET` in `.env` |
| A server says **Crashing** | Read its console. Too little memory and a mod that does not suit the version are the usual reasons |
| `You are not whitelisted on this server!` | Add that player's exact Minecraft name under **Players** |
| A server turned itself off | Nobody was playing. Change **Turn off when empty** in its settings; 0 leaves it on |
| Friends cannot connect | By default the servers answer only on the machine itself: see [letting players in](docs/deployment.md#letting-players-in) |

## Development

```bash
make run      # Postgres in Docker, then Respawn on http://127.0.0.1:8080
make check    # what CI runs
make help     # everything else
```

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE). Respawn is not made by or associated with Mojang or Microsoft. Running a server means accepting [Minecraft's EULA](https://aka.ms/MinecraftEULA), which the panel asks for. The servers run in [itzg/minecraft-server](https://github.com/itzg/docker-minecraft-server) and [itzg/minecraft-bedrock-server](https://github.com/itzg/docker-minecraft-bedrock-server).
