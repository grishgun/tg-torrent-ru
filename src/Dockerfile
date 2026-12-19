# Modified for TG Torrent RU (2026-12-20). Pin both stages and label the fork.
ARG VERSION=2.3.0-ru4

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS build

ARG TARGETOS TARGETARCH TARGETVARIANT
ARG VERSION
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Everything runs on the build platform: Go cross-compiles, and time zones are
# compiled in (timetzdata), so the runtime stage needs no package installs and
# every platform builds without emulation.
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} GOARM=${TARGETVARIANT#v} \
    go build -buildvcs=false -trimpath -tags timetzdata \
    -ldflags="-s -w -X github.com/pyed/transmission-telegram/v2/internal/config.Version=${VERSION}" \
    -o /transmission-telegram . \
 && mkdir -p /rootfs/config && chmod 0700 /rootfs/config

FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
ARG VERSION
LABEL org.opencontainers.image.source="https://github.com/grishgun/tg-torrent-ru" \
      org.opencontainers.image.description="Russian Telegram controls for Transmission, based on pyed/transmission-telegram" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"
# Alpine's base image already includes the CA bundle (ca-certificates-bundle).
COPY --from=build --chown=1000:1000 /rootfs/ /
COPY --from=build /transmission-telegram /transmission-telegram

# What the bot remembers, such as where notifications go; mount a volume
# at /config to keep it when the container is replaced.
ENV TT_STATE=/config/state.json

USER 1000:1000

ENTRYPOINT ["/transmission-telegram"]
