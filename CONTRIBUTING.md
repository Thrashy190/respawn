# Contributing

Thanks for helping. A few things make it quick.

## Set up

```bash
make run        # Postgres in Docker, then Respawn on http://127.0.0.1:8080
make web-dev    # the web app with hot reload on http://localhost:5173, using the Respawn from make run
make check      # gofmt, go vet, the Go tests, TypeScript and the web tests
make vuln       # known vulnerabilities in the dependencies (needs the internet); CI runs it too
```

You need Go 1.27, and Docker with Compose v2. Without Node, make uses its Docker image; only `make web-dev` needs it installed (22 or later). The first command writes a `.env` for development. If port 8080 is taken, add `RESPAWN_ADDR=127.0.0.1:8090` to it.

The Go tests use the database that `make db` starts, each in a schema of its own that is dropped afterwards.

## Guidelines

- **Code, comments, commit messages, docs and the interface are in English.**
- **Tests must pass offline and without starting game servers.** `internal/games` has a fake Docker and a fake catalogue.
- **Try changes to `internal/docker` and `internal/games/minecraft.go` with a real server** too: the fake one accepts anything.
- **Do not commit secrets or personal data.** `.env` is git-ignored.
- **A bug fix comes with a test** that names the real case it came from.
- **Update the docs in the same change** as the behaviour they describe.
- **Keep the web app light**: React and plain CSS, with colours through the tokens in `web/src/styles.css`.

## Commit messages and releases

Releases are automatic. When a push to `main` passes CI, [semantic-release](https://semantic-release.gitbook.io) reads the commit messages since the last tag, decides the version, tags it, publishes a GitHub release with the notes, and then the Docker image.

| Commit message | Means | `v1.2.3` becomes |
|---|---|---|
| `fix: keep the whitelist after a restore` | a bug fixed | `v1.2.4` |
| `feat: back up on a schedule` | something new | `v1.3.0` |
| a footer `BREAKING CHANGE: ...`, or `feat!:` | people must change something when updating | `v2.0.0` |
| `docs:`, `test:`, `refactor:`, `ci:`, `chore:` | nothing changes for people | no release |

Write what changes for the person using Respawn: the message becomes the release notes. One change per commit.

## Where things are

See [docs/architecture.md](docs/architecture.md).

## Reporting a security problem

Please do not open a public issue. See [SECURITY.md](SECURITY.md).

## Code of conduct

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
