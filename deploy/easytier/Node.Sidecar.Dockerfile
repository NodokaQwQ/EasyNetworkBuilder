FROM --platform=$BUILDPLATFORM golang:1.27.3-alpine3.23 AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
ENV CGO_ENABLED=0
COPY node/ ./
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags with_quic,with_utls -trimpath -ldflags="-s -w" -o /out/node-sidecar ./cmd/sidecar

FROM alpine:3.23
ARG ENB_VERSION=0.3.0
ARG ENB_REVISION=unknown
LABEL org.opencontainers.image.version=$ENB_VERSION \
      org.opencontainers.image.revision=$ENB_REVISION \
      org.opencontainers.image.source="https://github.com/NodokaQwQ/EasyNetworkBuilder" \
      org.opencontainers.image.licenses="GPL-3.0" \
      io.enb.component="node-sidecar" io.enb.node.line="lite"
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/node-sidecar /app/node-sidecar
COPY node/LICENSE /usr/share/licenses/enb/node-sidecar/LICENSE
ENTRYPOINT ["/app/node-sidecar"]
CMD ["--socket", "/run/enb/node-sidecar.sock", "--config", "/app/nodemgt/node.json"]
