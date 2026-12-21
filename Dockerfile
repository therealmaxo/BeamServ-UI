FROM --platform=$BUILDPLATFORM golang:1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /beamserv-ui ./cmd/beamserv-ui

# BeamMP builds its server for Debian 12, so that is the base
FROM debian:12-slim
LABEL org.opencontainers.image.source=https://github.com/therealmaxo/BeamServ-UI
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates liblua5.3-0 && rm -rf /var/lib/apt/lists/* \
 && mkdir /data && chown 1000:1000 /data
COPY --from=build /beamserv-ui /usr/local/bin/beamserv-ui
USER 1000:1000
ENV DATA_DIR=/data BEAMSERV_DOCKER=1
VOLUME /data
EXPOSE 3010 30814/tcp 30814/udp
HEALTHCHECK --interval=30s --timeout=6s --start-period=20s CMD ["beamserv-ui", "healthy"]
CMD ["beamserv-ui"]
