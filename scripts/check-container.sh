#!/usr/bin/env bash
# Builds the Docker image and checks that it works, and that Mailboxes, Clients and the
# Activity log are still there after the container is replaced.
#
# Usage: scripts/check-container.sh
#
# It needs Docker, curl and jq, but no mail server. It uses a free port and names of its
# own, and removes everything it created when it ends.
set -euo pipefail

cd "$(dirname "$0")/.."

name="mail-poller-check-$$-$RANDOM" # Of the image, the container and the volume.
work=$(mktemp -d)
service= # The address of the running container, such as http://127.0.0.1:49153.

clean_up() {
  local status=$?
  if [ "$status" -ne 0 ] && docker container inspect "$name" >/dev/null 2>&1; then
    echo "The container's log:" >&2
    docker logs "$name" >&2
  fi
  docker rm --force "$name" >/dev/null 2>&1 || true
  docker volume rm "$name" >/dev/null 2>&1 || true
  docker image rm "$name" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap clean_up EXIT

fail() {
  echo "FAILED: $*" >&2
  exit 1
}

# expect DESCRIPTION WANT GOT
expect() {
  [ "$2" = "$3" ] || fail "$1: want $2, got $3"
  echo "ok: $1"
}

# request CURL_ARGUMENT... prints the response, and fails when its status is an error.
request() {
  local response
  response=$(curl --silent --show-error --fail-with-body --max-time 60 "$@") || fail "curl $*: $response"
  printf '%s\n' "$response"
}

# as_admin PATH [CURL_ARGUMENT...] sends a management request. It needs sign_in first.
as_admin() {
  local path=$1
  shift
  request --cookie "$work/cookies" "$@" "$service/api/v1/admin/$path"
}

# post_json PATH JSON [CURL_ARGUMENT...]
post_json() {
  local path=$1 json=$2
  shift 2
  as_admin "$path" --header 'Content-Type: application/json' --data "$json" "$@"
}

sign_in() {
  post_json session "{\"password\": \"$admin_password\"}" --cookie-jar "$work/cookies" >/dev/null
}

usable_mailboxes() {
  request --user "$client_id:$client_secret" "$service/api/v1/mailboxes" | jq --compact-output .
}

start_container() {
  docker run --detach --name "$name" --publish 127.0.0.1::8080 --volume "$name:/data" \
    --env-file "$work/settings.env" "$name" >/dev/null
  service="http://$(docker port "$name" 8080/tcp)"
  for _ in {1..30}; do
    if curl --silent --fail --max-time 5 --output /dev/null "$service/api/v1/health"; then
      return
    fi
    sleep 1
  done
  fail "the service doesn't answer at $service"
}

docker build --load --tag "$name" .

admin_password="invented-password-$RANDOM"
cat >"$work/settings.env" <<SETTINGS
MAIL_POLLER_ADMIN_PASSWORD=$admin_password
MAIL_POLLER_ENCRYPTION_KEY=$(head -c 32 /dev/urandom | base64)
SETTINGS

start_container

user=$(docker top "$name" -o pid,uid | awk 'NR == 2 { print $2 }')
[ -n "$user" ] && [ "$user" != 0 ] || fail "the service runs as user ID '$user'"
echo "ok: the service runs as user ID $user, not as root"

# Without a build, the binary serves a placeholder that has no such files.
home_page=$(request "$service/")
[[ $home_page == */_nuxt/* ]] || fail "the image has no built dashboard"
echo "ok: the dashboard is built in"

sign_in
# Nothing listens there, so a connection test ends at once, right after the service has
# decrypted the password.
post_json mailboxes '{"name": "sign-up", "host": "127.0.0.1", "port": 993, "tlsMode": "implicit",
  "username": "qa@example.com", "password": "invented-password"}' >/dev/null
client=$(post_json clients '{"name": "Check", "mailboxes": ["sign-up"]}')
client_id=$(jq --raw-output .clientId <<<"$client")
client_secret=$(jq --raw-output .clientSecret <<<"$client")
expect "the Client can use the Mailbox" '{"mailboxes":[{"name":"sign-up"}]}' "$(usable_mailboxes)"

mailbox_before=$(as_admin mailboxes/sign-up)
client_before=$(as_admin "clients/$client_id")
activity_before=$(as_admin activity)

docker stop "$name" >/dev/null
docker rm "$name" >/dev/null
start_container
sign_in

expect "the Mailbox is still there" "$mailbox_before" "$(as_admin mailboxes/sign-up)"
expect "the Client is still there" "$client_before" "$(as_admin "clients/$client_id")"
expect "the client secret still works" '{"mailboxes":[{"name":"sign-up"}]}' "$(usable_mailboxes)"

# Newest first, so the entries from before the replacement come last.
actions='[.entries[].action]'
expect "the Activity log had the actions so far" \
  '["client_read","mailbox_read","mailbox_list","client_create","mailbox_create","sign_in"]' \
  "$(jq --compact-output "$actions" <<<"$activity_before")"
still_there=$(as_admin activity | jq --argjson before "$activity_before" \
  '.entries[-($before.entries | length):] == $before.entries')
expect "the Activity log still has their entries" true "$still_there"

# With the password lost, the error would be mailbox_password_unreadable.
outcome=$(curl --silent --max-time 60 --cookie "$work/cookies" --request POST \
  "$service/api/v1/admin/mailboxes/sign-up/connection-test" | jq --raw-output .error.code)
expect "the Mailbox's password can still be decrypted" mailbox_unreachable "$outcome"
