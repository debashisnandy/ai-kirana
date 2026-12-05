# Galla AI backend — Go build (stdlib only, no external deps).
# Targets: test (go test -race), fake-gemini (local Gemini stand-in, never deployed), default = API server.
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/fake-gemini ./cmd/fake-gemini \
 && CGO_ENABLED=0 go vet ./...

# Test image: Debian Go (cgo available) so the race detector runs (QA D-25). The repo is
# mounted read-only at /repo by compose so the .env.example and contract parity tests run too.
FROM golang:1.22-bookworm AS test
WORKDIR /src
COPY go.mod ./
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
