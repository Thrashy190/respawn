# syntax=docker/dockerfile:1

# The web app and the binary are built on the machine running the build, whatever the target: the web app is the same
# everywhere and Go cross-compiles, so an arm64 image costs no emulated compiling. Only the last stage is the target's.

# ---- Build the web app (React + TypeScript) ----
# Debian rather than Alpine: TypeScript 7 and Vite ship native binaries built against glibc.
FROM --platform=$BUILDPLATFORM node:26-bookworm-slim AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- Build the respawn binary (the web app is embedded in it) ----
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web /web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/respawn ./cmd/respawn

# ---- Runtime: one static binary, no shell ----
# It runs as root inside the container because Docker's socket belongs to root there. With rootless Docker that root is
# the ordinary user Docker runs as. docker-compose.yml takes every capability away.
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/respawn /respawn
ENV RESPAWN_ADDR=":8080" RESPAWN_DATA_DIR="/data"
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=5 CMD ["/respawn", "healthcheck"]
ENTRYPOINT ["/respawn"]
CMD ["serve"]
