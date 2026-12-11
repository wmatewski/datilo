FROM node:26.15.0-alpine AS web-build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM tailscale/tailscale:v1.106.4 AS tailscale-cli

FROM golang:1.26.12-alpine AS server-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY web/embed.go ./web/embed.go
COPY --from=web-build /src/web/dist ./web/dist
RUN mkdir -p /state /data /run/datilo-connectors /run/tailscale && chown 65532:65532 /state /data /run/datilo-connectors \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/datilo ./cmd/datilo

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=server-build /out/datilo /datilo
COPY --from=tailscale-cli /usr/local/bin/tailscale /tailscale
COPY --from=server-build --chown=65532:65532 /state /state
COPY --from=server-build --chown=65532:65532 /data /data
ENV DATILO_ADDR=:8080 DATILO_STATE_DIR=/state DATILO_DATA_DIR=/data DATILO_CONNECTOR_DIR=/run/datilo-connectors DATILO_TAILSCALE_CLI=/tailscale
EXPOSE 8080 8443
VOLUME ["/state", "/data"]
ENTRYPOINT ["/datilo"]
