ARG EASYTIER_IMAGE=easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20
FROM ${EASYTIER_IMAGE} AS easytier
FROM --platform=$BUILDPLATFORM node:26-alpine3.23 AS frontend
WORKDIR /web
COPY head/frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY head/frontend/ ./
RUN npm run build
COPY enb-theme/ /enb-theme/
RUN ln -sfn /web/node_modules /enb-theme/node_modules && npm --prefix /enb-theme run build
FROM golang:1.27.3-alpine3.23 AS build
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY head/backend/ .
COPY --from=frontend /web/dist ./web/public/systemUI/dist
COPY --from=frontend /enb-theme/Lite-theme.json ./web/public/bundledThemes/enb-theme/Lite-theme.json
COPY --from=frontend /enb-theme/preview.png ./web/public/bundledThemes/enb-theme/preview.png
COPY --from=frontend /enb-theme/dist ./web/public/bundledThemes/enb-theme/dist
ENV CGO_ENABLED=1 GODEBUG=http2client=0
ARG ENB_VERSION=0.4.9.2
ARG ENB_REVISION=unknown
RUN --mount=type=cache,id=enb-head-modules,target=/go/pkg/mod --mount=type=cache,id=enb-head-build,target=/root/.cache/go-build go build -trimpath -ldflags "-s -w -linkmode external -extldflags '-static' -X github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils.CurrentVersion=${ENB_VERSION} -X github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils.VersionHash=${ENB_REVISION}" -o /out/head .

FROM scratch AS native-head
COPY --from=build /out/head /enb-head
COPY LICENSE UPSTREAM.md /licenses/
COPY LICENSES/MITNC.txt /licenses/LICENSES/
COPY head/backend/LICENSE head/backend/NOTICE /licenses/head/backend/
COPY head/frontend/LICENSE head/frontend/LICENSING.md /licenses/head/frontend/
COPY deploy/native/enb-head.service /enb-head.service
COPY deploy/native/enb-native-updater.service /enb-native-updater.service
COPY deploy/updater/enb-updater.py /enb-updater.py

FROM alpine:3.23
ARG ENB_VERSION=0.4.9.2
ARG ENB_REVISION=unknown
LABEL org.opencontainers.image.version=$ENB_VERSION org.opencontainers.image.revision=$ENB_REVISION org.opencontainers.image.source="https://github.com/NodokaQwQ/EasyNetworkBuilder" io.enb.component="head"
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
ENV GIN_MODE=release LITE_DEPLOYMENT=docker TZ=Asia/Shanghai
# Verify this path against the pinned EasyTier image before building.
COPY --from=easytier /usr/local/bin/easytier-cli /usr/local/bin/easytier-cli
COPY --from=build /out/head /app/head
# Retain the old executable path for existing Compose command overrides.
RUN ln -s head /app/Lite
COPY LICENSE /usr/share/licenses/enb/LICENSE
COPY LICENSES/ /usr/share/licenses/enb/LICENSES/
COPY head/backend/LICENSE head/backend/NOTICE /usr/share/licenses/enb/head/
COPY head/frontend/LICENSE head/frontend/LICENSING.md /usr/share/licenses/enb/head-web/
CMD ["/app/head", "server"]
