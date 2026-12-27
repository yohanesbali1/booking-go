# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM alpine:3.20
RUN apk add --no-cache ca-certificates \
    && mkdir -p /app/logs \
    && chown -R 65534:65534 /app
WORKDIR /app
COPY --from=build /out/api /app/api
ENV APP_PORT=8080
ENV LOG_DIR=/app/logs
EXPOSE 8080
USER 65534:65534
CMD ["/app/api"]
