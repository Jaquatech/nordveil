# Builds one service: docker build --build-arg SERVICE=agent|core
ARG SERVICE

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY agent ./agent
COPY core ./core
COPY internal ./internal
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./${SERVICE}

# The UI is built into /ui. Only core ships it; the agent gets an empty /ui and needs no npm.
FROM node:24-alpine AS ui-build
WORKDIR /src/ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui ./
RUN npm run build && mv dist /ui

FROM ui-build AS core-assets

FROM alpine:3.22 AS agent-assets
RUN mkdir /ui

FROM ${SERVICE}-assets AS assets

FROM alpine:3.22
COPY --from=build /out/app /app
COPY --from=assets /ui /ui
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/app"]
