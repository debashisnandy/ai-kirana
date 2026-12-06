# Galla AI backend — Go build (standard library plus pgx; execution-plan v4 dependency policy).
# Targets: test (go test -race), fake-gemini (local Gemini stand-in, never deployed),
# service-static / service-media (one GKE service per build, --build-arg SERVICE=<cmd name>),
# default = Cloud Run API server (until P22 retires it).
ARG GO_VERSION=1.27.4
FROM golang:${GO_VERSION}-alpine AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal

FROM source AS build
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/fake-gemini ./cmd/fake-gemini \
 && CGO_ENABLED=0 go vet ./...

# Test image: Debian Go (cgo available) so the race detector runs (QA D-25). The repo is
# mounted read-only at /repo by compose so the .env.example and contract parity tests run too.
FROM golang:${GO_VERSION}-trixie AS test
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ENV CGO_ENABLED=1
CMD ["go", "test", "./...", "-count=1", "-race", "-cover"]

# Local Gemini stand-in for the compose stack and QA. Not part of any deployment.
FROM alpine:3.20 AS fake-gemini
RUN apk add --no-cache wget && adduser -D -u 10001 app
COPY --from=build /out/fake-gemini /usr/local/bin/fake-gemini
USER app
ENV FAKE_GEMINI_PORT=8090
EXPOSE 8090
HEALTHCHECK --interval=5s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:8090/healthz || exit 1
CMD ["fake-gemini"]

# ---- GKE services (P15 layout; each cmd is added by P17–P20) ----
# Build one service: docker build --target service-static --build-arg SERVICE=record-service backend
FROM source AS service-build
ARG SERVICE
RUN test -n "$SERVICE" && test -d "./cmd/$SERVICE" || { echo "cmd/$SERVICE does not exist yet"; exit 1; }
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/service "./cmd/$SERVICE"

# api-gateway, analysis-service, record-service, dlq-handler: no shell, non-root.
FROM gcr.io/distroless/static-debian12:nonroot AS service-static
COPY --from=service-build /out/service /service
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/service"]

# voice-service, transcript-service: FFmpeg (decode, RNNoise via arnndn, span cutting). P18 adds
# ONNX Runtime and the pinned Silero VAD and RNNoise model files (checked by SHA-256) here.
FROM debian:trixie-slim AS service-media
RUN apt-get update \
 && apt-get upgrade -y \
 && apt-get install -y --no-install-recommends ffmpeg ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --uid 10001 --no-create-home app
COPY --from=service-build /out/service /service
USER 10001
EXPOSE 8080
ENTRYPOINT ["/service"]

# API server (default target; the image deployed to Cloud Run).
FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/server /app/server
RUN mkdir -p /app/data && chown -R app:app /app
USER app
ENV PORT=8080 DATA_DIR=data
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/app/server"]
