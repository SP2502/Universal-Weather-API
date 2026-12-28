# Build stage
FROM golang:1.27.4-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /gateway ./cmd/gateway && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /uapctl ./cmd/uapctl

# Shared run stage
FROM alpine:3.24@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a AS runtime

RUN addgroup -S appgroup && adduser -S appuser -G appgroup
USER appuser

WORKDIR /home/appuser
COPY --from=builder /gateway /usr/local/bin/gateway
COPY --from=builder /uapctl /usr/local/bin/uapctl

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]

# Local noncommercial evaluation only: docker build --target demo
# Containers must listen on 0.0.0.0 to be published; publish on 127.0.0.1.
FROM runtime AS demo
ENV APP_BIND_HOST=0.0.0.0
ENTRYPOINT ["/usr/local/bin/gateway", "--demo"]

# Default image. Keep this stage last so a plain build is never the demo.
FROM runtime AS release
