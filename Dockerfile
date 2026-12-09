# Build on the native platform and cross-compile: no emulation for arm64.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /app

RUN apk add --no-cache upx

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o netflix-household-autovalidator ./cmd && \
    upx --best --lzma netflix-household-autovalidator


FROM debian:trixie-slim

WORKDIR /

RUN apt-get update && apt-get install -y --no-install-recommends \
     chromium ca-certificates tini && \
     apt-get clean && rm -rf /var/lib/apt/lists/* && \
     useradd --create-home --uid 10001 app

COPY --from=builder /app/netflix-household-autovalidator /netflix-household-autovalidator

USER app

HEALTHCHECK --interval=5m --timeout=30s --start-period=2m \
    CMD ["/netflix-household-autovalidator", "-healthcheck"]

# tini reaps the Chromium processes orphaned by a crash and forwards signals.
ENTRYPOINT ["/usr/bin/tini", "--", "/netflix-household-autovalidator"]
