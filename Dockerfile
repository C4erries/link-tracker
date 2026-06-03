ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS build-base
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

FROM build-base AS build-bot
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/bot ./cmd/bot

FROM build-base AS build-scrapper
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/scrapper ./cmd/scrapper

FROM build-base AS build-ai-agent
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/ai-agent ./cmd/ai-agent

FROM alpine:3.21 AS runtime-base
RUN apk add --no-cache ca-certificates wget && \
    addgroup -S app && adduser -S -G app app
USER app
WORKDIR /app

FROM runtime-base AS bot
COPY --from=build-bot /out/bot /app/bot
COPY --chown=app:app configs/bot.yaml /app/configs/bot.yaml

EXPOSE 8080 8011

ENTRYPOINT ["/app/bot"]

FROM runtime-base AS scrapper
COPY --from=build-scrapper /out/scrapper /app/scrapper
COPY --chown=app:app configs/scrapper.yaml /app/configs/scrapper.yaml

EXPOSE 8081

ENTRYPOINT ["/app/scrapper"]

FROM runtime-base AS ai-agent
COPY --from=build-ai-agent /out/ai-agent /app/ai-agent
COPY --chown=app:app configs/ai-agent.yaml /app/configs/ai-agent.yaml

ENTRYPOINT ["/app/ai-agent"]

FROM runtime-base AS bot-prebuilt
COPY --chown=app:app .integration/bin/bot /app/bot
COPY --chown=app:app configs/bot.yaml /app/configs/bot.yaml

EXPOSE 8080 8011

ENTRYPOINT ["/app/bot"]

FROM runtime-base AS scrapper-prebuilt
COPY --chown=app:app .integration/bin/scrapper /app/scrapper
COPY --chown=app:app configs/scrapper.yaml /app/configs/scrapper.yaml

EXPOSE 8081

ENTRYPOINT ["/app/scrapper"]
