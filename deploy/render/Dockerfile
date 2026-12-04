# syntax=docker/dockerfile:1
#
# Single-container image for Render (or any platform that runs one container
# per service): nginx serves the SPA and proxies to the Go API, which listens
# on localhost only. Build context: the repository root.

# ---- API -------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ .
ARG TARGETOS=linux
ARG TARGETARCH
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ---- SPA -------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY frontend/ .
ENV VITE_API_BASE_URL=/api/v1
RUN npm run build

# ---- Runtime ---------------------------------------------------------------
FROM nginxinc/nginx-unprivileged:stable-alpine
USER root
RUN apk add --no-cache ca-certificates tzdata
COPY frontend/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY frontend/nginx-security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=web /app/dist /usr/share/nginx/html
COPY --from=api /out/api /usr/local/bin/api
COPY --from=api /out/migrate /usr/local/bin/migrate
COPY --chmod=0755 deploy/render/start.sh /usr/local/bin/start.sh
USER 101

ENV API_UPSTREAM=127.0.0.1:8081 \
    HTTP_ADDR=127.0.0.1:8081 \
    NGINX_PORT=10000 \
    TRUST_CLOUDFRONT_VIEWER_ADDRESS=off \
    TRUST_FORWARDED_FOR_LAST=off \
    APP_ENV=production \
    COOKIE_SECURE=true \
    TRUST_PROXY=true

EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/start.sh"]
