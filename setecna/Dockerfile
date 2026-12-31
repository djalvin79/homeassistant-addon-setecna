# Build the Go service for the target architecture using the native build platform.
FROM --platform=$BUILDPLATFORM golang:1.24 AS build-stage
ARG TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o app ./cmd/main.go

# Runtime image. The Home Assistant base image is a multi-architecture manifest.
FROM ghcr.io/home-assistant/base:3.23
ARG BUILD_ARCH
ARG TEMPIO_VERSION="2021.09.0"

RUN \
    curl -sSLf -o /usr/bin/tempio \
    "https://github.com/home-assistant/tempio/releases/download/${TEMPIO_VERSION}/tempio_${BUILD_ARCH}" \
    && chmod 0755 /usr/bin/tempio

COPY rootfs /
COPY --from=build-stage /app/app /usr/bin/app

LABEL \
    org.opencontainers.image.title="Home Assistant Add-on: Setecna REG system" \
    org.opencontainers.image.description="Setecna REG system integration for Home Assistant." \
    org.opencontainers.image.source="https://github.com/djalvin79/homeassistant-addon-setecna" \
    org.opencontainers.image.licenses="Apache-2.0"
