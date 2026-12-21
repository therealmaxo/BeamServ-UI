FROM golang:1-alpine AS build
WORKDIR /src
COPY . .
ARG VERSION=1.0.0 GOFLAGS=
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build mkdir -p /out/99.0.0 \
 && go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/beamserv-ui ./cmd/beamserv-ui \
 && go build -trimpath -ldflags "-s -w -X main.version=99.0.0" -o /out/99.0.0/beamserv-ui ./cmd/beamserv-ui \
 && go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /playground ./playground

FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates liblua5.3-0 mariadb-server samba \
 && rm -rf /var/lib/apt/lists/* /var/lib/mysql
COPY --from=build /out /usr/lib/playground
COPY --from=build /playground /usr/local/bin/playground
VOLUME /data
EXPOSE 3020 3021 3022
CMD ["playground"]
