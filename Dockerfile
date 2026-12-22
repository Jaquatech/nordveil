# Builds one service: docker build --build-arg SERVICE=agent|core
ARG SERVICE

FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum bundled.go README.md CHANGELOG.md ./
RUN go mod download
COPY docs ./docs
COPY agent ./agent
COPY core ./core
COPY internal ./internal
COPY ui/package.json ui/package-lock.json ./ui/
ARG SERVICE
ARG VERSION=0.5.0
RUN --mount=type=bind,source=.,target=/ctx,readonly \
    COMMIT=unknown; \
    if [ -f /ctx/.git/HEAD ]; then \
      HEAD=$(tr -d '\r\n' < /ctx/.git/HEAD); \
      case "$HEAD" in \
        ref:\ *) \
          REF=${HEAD#ref: }; \
          if [ -f "/ctx/.git/$REF" ]; then COMMIT=$(cut -c1-7 "/ctx/.git/$REF"); \
          elif [ -f /ctx/.git/packed-refs ]; then \
            FOUND=$(awk -v r="$REF" '$2==r {print $1; exit}' /ctx/.git/packed-refs); \
            [ -n "$FOUND" ] && COMMIT=$(printf '%s' "$FOUND" | cut -c1-7); \
          fi ;; \
        *) COMMIT=$(printf '%s' "$HEAD" | cut -c1-7) ;; \
      esac; \
    fi; \
    BUILT=$(date -u +%Y-%m-%dT%H:%M:%SZ); \
    CGO_ENABLED=0 go build -trimpath \
      -ldflags="-s -w -X github.com/Jaquatech/nordveil/internal/version.Version=${VERSION} -X github.com/Jaquatech/nordveil/internal/version.Commit=${COMMIT} -X github.com/Jaquatech/nordveil/internal/version.Built=${BUILT}" \
      -o /out/app ./${SERVICE}

# The UI is built into /ui. Only core ships it; the agent gets an empty /ui and needs no npm.
FROM node:24-alpine AS ui-build
WORKDIR /src/ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui ./
RUN npm run build && mv dist /ui

FROM ui-build AS core-assets

FROM alpine:3.24 AS agent-assets
RUN mkdir /ui

FROM ${SERVICE}-assets AS assets

FROM alpine:3.24
COPY --from=build /out/app /app
COPY --from=assets /ui /ui
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/app"]
