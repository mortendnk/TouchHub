# TouchHub container image: distroless runtime with a separate static ffmpeg
# binary (for HLS stations). Build from the repository root:
#   docker build -f deploy/docker/Dockerfile -t touchhub .

FROM node:22-bookworm-slim AS web
WORKDIR /src/server/web
COPY server/web/package.json server/web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY server/web/ ./
RUN npm run build

FROM golang:1.27-bookworm AS build
ARG VERSION=dev
ARG COMMIT=none
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/mortendnk/touchhub/server/internal/version.Version=${VERSION} -X github.com/mortendnk/touchhub/server/internal/version.Commit=${COMMIT}" \
      -o /out/ ./cmd/touchhubd ./cmd/touchhub-cli  && mkdir -p /out/data

# ffmpeg runs as its own process; nothing of it is linked into touchhubd.
FROM mwader/static-ffmpeg:9.0.2-1 AS ffmpeg

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/touchhubd /out/touchhub-cli /usr/local/bin/
COPY --from=ffmpeg /ffmpeg /usr/local/bin/ffmpeg
# A named volume takes over this owner, so the nonroot user can write /data.
COPY --from=build --chown=65532:65532 /out/data /data
ENV TOUCHHUB_DATA_DIR=/data \
    TOUCHHUB_LISTEN=:8000 \
    TOUCHHUB_FFMPEG=/usr/local/bin/ffmpeg
VOLUME ["/data"]
EXPOSE 8000
USER nonroot:nonroot
HEALTHCHECK NONE
ENTRYPOINT ["/usr/local/bin/touchhubd", "-config", "/data/config.yaml"]
