# syntax=docker/dockerfile:1

# ---- Build stage -----------------------------------------------------------
# Runs on the build machine's own architecture: the output is static files,
# so building an arm64 image does not need emulation here.
FROM --platform=$BUILDPLATFORM node:24-alpine AS build
WORKDIR /app

COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund

COPY . .
# The API is served from the same origin through nginx.
ENV VITE_API_BASE_URL=/api/v1
RUN npm run build

# ---- Runtime stage ---------------------------------------------------------
FROM nginxinc/nginx-unprivileged:stable-alpine
# Rendered to /etc/nginx/conf.d/default.conf by the image's entrypoint (envsubst).
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY nginx-security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=build /app/dist /usr/share/nginx/html

ENV API_UPSTREAM=backend:8080 \
    NGINX_PORT=8080 \
    TRUST_CLOUDFRONT_VIEWER_ADDRESS=off \
    TRUST_FORWARDED_FOR_LAST=off

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/ >/dev/null || exit 1
