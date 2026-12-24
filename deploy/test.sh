#!/bin/sh
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
export PK_TEST_CADDYFILE="$tmp/Caddyfile"
sed 's/storage uncloud/auto_https disable_redirects/' caddy/global.Caddyfile > "$PK_TEST_CADDYFILE"
cat Caddyfile >> "$PK_TEST_CADDYFILE"
project=perseus-test-$(openssl rand -hex 8)
compose() { docker compose -p "$project" -f compose.yaml "$@"; }
cleanup() {
  compose down -v
  rm -f "$PK_TEST_CADDYFILE" "$tmp/ca.pem" "$tmp/cookies" "$tmp/body" "$tmp/headers" "$tmp/password"
  rmdir "$tmp"
}
trap cleanup EXIT
compose up --build -d
admin() { compose exec -T iam node admin.js "$@"; }
openssl rand -hex 24 | tr -d "\n" > "$tmp/password"
admin bootstrap admin@example.test < "$tmp/password"
compose cp gateway:/data/caddy/pki/authorities/local/root.crt "$tmp/ca.pem"
iam=https://iam.perseus.test
demo=https://demo.perseus.test
expect() {
  expected=$1
  echo "check $expected"
  shift
  status=$(curl --silent --show-error --max-time 10 --cacert "$tmp/ca.pem" \
    --connect-to iam.perseus.test:443:127.0.0.1:8443 --connect-to demo.perseus.test:443:127.0.0.1:8443 \
    --connect-to other.perseus.test:443:127.0.0.1:8443 -b "$tmp/cookies" -c "$tmp/cookies" -D "$tmp/headers" -o "$tmp/body" -w '%{http_code}' "$@")
  if [ "$status" != "$expected" ]; then echo "Expected $expected, got $status" >&2; exit 1; fi
}
location() { awk 'tolower($1)=="location:" {sub(/\r$/,"",$2);print $2}' "$tmp/headers"; }
expect 200 https://other.perseus.test/
expect 200 "$demo/" -H 'Cookie: native=ok; __Host-pk-access=secret; __Host-pk-proof=secret; more=1' -H 'Authorization: Bearer native'
grep -Fq 'Cookies [native=ok; more=1] Auth [Bearer native]' "$tmp/body"
expect 404 "$iam/verify"
expect 404 "$iam/api/auth/sign-up/email"
expect 200 "$demo/api/private" -H 'X-Perseus-Operator: forged'
if grep -q forged "$tmp/body"; then exit 1; fi
admin policy demo.perseus.test protected
expect 200 http://127.0.0.1:8083/.uncloud-verify
expect 401 http://127.0.0.1:8083/ -H 'Host: demo.perseus.test'
compose exec -T gateway caddy reload --force --config /etc/caddy/Caddyfile
expect 401 "$demo/" -H 'X-Pk-Host: other.perseus.test' -H 'Host: DEMO.perseus.test'
expect 200 https://other.perseus.test/
expect 401 "$demo/api/private" -H 'X-Perseus-Operator: forged'
expect 303 "$demo/" -H 'Accept: text/html'
login=$(location)
expect 200 "$login"
grep -q 'Operator sign in' "$tmp/body"
expect 303 "$iam/login" -d "request=${login##*=}" -H "Origin: $iam" -d 'email=admin@example.test' --data-urlencode "password@$tmp/password"
[ "$(location)" = "$login" ]
expect 403 "$login"
expect 200 "$iam/"
grep -q 'Access control' "$tmp/body"
expect 303 "$iam/manage" -H "Origin: $iam" -d 'action=grant&email=admin@example.test&service=demo.perseus.test'
[ "$(location)" = '/?notice=saved' ]
expect 303 "$login"
callback=$(location)
expect 303 "$callback"
expect 403 "$callback"
expect 200 "$demo/api/private" -H 'X-Perseus-Operator: forged'
grep -q 'Protected demo. Operator .' "$tmp/body"
if grep -q forged "$tmp/body"; then exit 1; fi
compose up -d --force-recreate iam
expect 200 "$demo/" --retry 5 --retry-all-errors --retry-delay 1
compose exec -T iam node health.js
admin revoke admin@example.test demo.perseus.test
expect 403 "$demo/"
expect 303 "$iam/manage" -H "Origin: $iam" -d 'action=policy&service=demo.perseus.test&mode=allowed'
expect 200 "$demo/"
compose stop iam
expect 502 "$demo/"
expect 502 https://other.perseus.test/
echo 'Caddy access and persistence checks passed'
