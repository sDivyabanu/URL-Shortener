#!/bin/sh
# Runs the Go API (localhost only) and nginx in one container.
# - nginx listens on $PORT (set by the platform; Render's default is 10000).
# - Public URLs default to the platform's URL (Render: RENDER_EXTERNAL_URL).
# - SIGTERM is forwarded to both processes so the API can drain its click queue.
set -eu

export NGINX_PORT="${PORT:-${NGINX_PORT:-10000}}"
public_url="${BASE_URL:-${RENDER_EXTERNAL_URL:-}}"
if [ -z "$public_url" ]; then
  echo "start.sh: set BASE_URL (or run on Render, which provides RENDER_EXTERNAL_URL)" >&2
  exit 1
fi
export BASE_URL="$public_url"
export FRONTEND_URL="${FRONTEND_URL:-$public_url}"
export CORS_ALLOWED_ORIGINS="${CORS_ALLOWED_ORIGINS:-$public_url}"

/usr/local/bin/api &
api_pid=$!

# The nginx image's entrypoint renders /etc/nginx/templates/*.template, then execs nginx.
/docker-entrypoint.sh nginx -g 'daemon off;' &
nginx_pid=$!

shutdown() {
  kill -TERM "$nginx_pid" "$api_pid" 2>/dev/null || true
}
trap shutdown TERM INT

# Exit as soon as either process stops, taking the other down with it.
while kill -0 "$api_pid" 2>/dev/null && kill -0 "$nginx_pid" 2>/dev/null; do
  sleep 1
done
shutdown
api_status=0
wait "$api_pid" 2>/dev/null || api_status=$?
wait "$nginx_pid" 2>/dev/null || true
exit "$api_status"
