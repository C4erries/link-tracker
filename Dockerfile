# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS build-base
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

FROM build-base AS build-bot
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/bot ./cmd/bot

FROM build-base AS build-scrapper
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/scrapper ./cmd/scrapper

FROM gcr.io/distroless/static-debian12:nonroot AS runtime-base
WORKDIR /app

COPY --from=build-base /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

FROM runtime-base AS bot
COPY --from=build-bot /out/bot /app/bot
COPY --chown=nonroot:nonroot configs/bot.yaml /app/configs/bot.yaml

EXPOSE 8080

ENTRYPOINT ["/app/bot"]

FROM runtime-base AS scrapper
COPY --from=build-scrapper /out/scrapper /app/scrapper
COPY --chown=nonroot:nonroot configs/scrapper.yaml /app/configs/scrapper.yaml

EXPOSE 8081

ENTRYPOINT ["/app/scrapper"]
