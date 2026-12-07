#!/usr/bin/env bash
set -eu

root=$(mktemp -d)
printf '%s\n' '<?php echo getmypid();' > "$root/index.php"
export AIKIDO_TOKEN="AIK_TOKEN_TEST_${root##*/}"
export AIKIDO_ENDPOINT=http://127.0.0.1:1/
export AIKIDO_REALTIME_ENDPOINT=$AIKIDO_ENDPOINT

unshare --fork --pid --mount-proc --kill-child php -S 127.0.0.1:18080 -t "$root" &
server=$!
trap 'kill -KILL "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true; rm -r "$root"' EXIT

pid=$(curl --fail --silent --show-error --retry-connrefused --retry 5 --max-time 10 http://127.0.0.1:18080/)
if [[ "$pid" != 1 ]]; then
  echo "Expected PHP to serve the request as PID 1, got '$pid'" >&2
  exit 1
fi

registration=$(grep -hF "Server \"AIK_RUNTIME_***${AIKIDO_TOKEN: -4}\" (server PID:" /var/log/aikido-*/aikido-agent-*-main.log)
echo "$registration"
[[ "$registration" == *"(server PID: 1) registered successfully!"* ]]
