#!/usr/bin/env bash
# End-to-end checks against a deployed URL shortener.
#   usage: scripts/smoke-test.sh https://dxxxxxxxx.cloudfront.net
# Creates a throwaway account (smoke-<timestamp>@example.com) and a few links.
set -uo pipefail

BASE="${1:?usage: smoke-test.sh <app-url>}"
BASE="${BASE%/}"
JAR="$(mktemp)"; BODY="$(mktemp)"; HDRS="$(mktemp)"
trap 'rm -f "$JAR" "$BODY" "$HDRS"' EXIT
PASS=0; FAIL=0
ok()   { PASS=$((PASS+1)); printf '  \033[32mPASS\033[0m %s\n' "$1"; }
bad()  { FAIL=$((FAIL+1)); printf '  \033[31mFAIL\033[0m %s\n' "$1"; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected $3, got $2)"; fi; }
json()  { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" "$BODY" | head -1; }

# req METHOD PATH [json-body] [extra curl args...] -> prints status, body in $BODY, headers in $HDRS
req() {
  local m="$1" p="$2" d="${3:-}"; shift 3 2>/dev/null || shift $#
  local args=(-s -o "$BODY" -D "$HDRS" -w '%{http_code}' -X "$m" -b "$JAR" -c "$JAR")
  [ -n "${TOKEN:-}" ] && args+=(-H "Authorization: Bearer $TOKEN")
  [ -n "$d" ] && args+=(-H 'Content-Type: application/json' --data "$d")
  curl "${args[@]}" "$@" "$BASE$p"
}

echo "Target: $BASE"
echo "== Transport"
host="${BASE#https://}"
check "HTTP redirects to HTTPS" "$(curl -s -o /dev/null -w '%{http_code}' "http://$host/")" "301"
check "SPA served" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/dashboard/links")" "200"
check "liveness" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/health")" "200"
ready="$(curl -s "$BASE/ready")"
[[ "$ready" == *'"postgres":"up"'* ]] && ok "PostgreSQL reachable" || bad "PostgreSQL reachable ($ready)"
[[ "$ready" == *'"redis":"up"'* ]] && ok "Valkey reachable (TLS + AUTH)" || bad "Valkey reachable ($ready)"

echo "== Auth"
EMAIL="smoke-$(date +%s)@example.com"
check "register" "$(req POST /api/v1/auth/register "{\"email\":\"$EMAIL\",\"password\":\"Smoke-test-1\",\"name\":\"Smoke\"}")" "201"
TOKEN="$(json access_token)"
cookie="$(grep -i '^set-cookie: refresh_token' "$HDRS" | tr -d '\r')"
[[ "$cookie" == *HttpOnly* && "$cookie" == *Secure* && "$cookie" == *SameSite=Strict* ]] \
  && ok "refresh cookie is HttpOnly; Secure; SameSite=Strict" || bad "refresh cookie flags: $cookie"
check "me" "$(req GET /api/v1/auth/me)" "200"
check "login" "$(TOKEN='' req POST /api/v1/auth/login "{\"email\":\"$EMAIL\",\"password\":\"Smoke-test-1\"}")" "200"
TOKEN="$(json access_token)"
check "refresh (cookie rotation)" "$(TOKEN='' req POST /api/v1/auth/refresh)" "200"
TOKEN="$(json access_token)"

echo "== Links"
check "shorten" "$(req POST /api/v1/urls '{"url":"https://example.com/smoke/a"}')" "201"
SHORT="$(json short_url)"; CODE="$(json short_code)"
[[ "$SHORT" == "$BASE/$CODE" ]] && ok "short URL uses the public origin ($SHORT)" || bad "short URL origin: $SHORT"
loc="$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$BASE/$CODE")"
check "redirect" "$loc" "302 https://example.com/smoke/a"
curl -s -o /dev/null "$BASE/$CODE"   # second hit: served from the Valkey cache
check "unknown code is 404" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/nope-$(date +%s)")" "404"

ALIAS="smk$(date +%s)"
check "alias with click limit 2" "$(req POST /api/v1/urls "{\"url\":\"https://example.com/smoke/b\",\"alias\":\"$ALIAS\",\"max_clicks\":2}")" "201"
LID="$(json id)"
codes="$(for i in 1 2 3; do curl -s -o /dev/null -w '%{http_code} ' "$BASE/$ALIAS"; done)"
check "click limit enforced" "$codes" "302 302 410 "

EXP="$(date -u -d '+20 seconds' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+20S +%Y-%m-%dT%H:%M:%SZ)"
check "link expiring in 20s" "$(req POST /api/v1/urls "{\"url\":\"https://example.com/smoke/c\",\"expires_at\":\"$EXP\"}")" "201"
ECODE="$(json short_code)"
check "redirects before expiry" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/$ECODE")" "302"
echo "  ... waiting 25s for expiry"; sleep 25
check "gone after expiry (cache TTL capped at expiry)" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/$ECODE")" "410"

echo "== Analytics"
sleep 3   # clicks are recorded asynchronously
req GET "/api/v1/analytics/urls/$LID?days=7" >/dev/null
[[ "$(cat "$BODY")" == *'"clicks_in_period":2'* ]] && ok "clicks recorded (2)" || bad "clicks recorded: $(head -c 300 "$BODY")"
check "overview" "$(req GET '/api/v1/analytics/overview?days=7')" "200"
check "QR code" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/qr/$CODE")" "200"

echo "== Logout"
check "logout" "$(req POST /api/v1/auth/logout)" "204"
check "token rejected after logout" "$(req GET /api/v1/auth/me)" "401"
check "refresh rejected after logout" "$(TOKEN='' req POST /api/v1/auth/refresh)" "401"

echo
echo "Passed: $PASS  Failed: $FAIL"
[ "$FAIL" -eq 0 ]
