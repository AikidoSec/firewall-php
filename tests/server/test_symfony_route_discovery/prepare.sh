#!/usr/bin/env bash
set -euo pipefail

php_version=$(php -n -r 'echo PHP_VERSION_ID;')
if [[ "$1" != php-built-in ]] || (( php_version < 80200 )); then
    echo "Skipping Symfony route discovery: requires the built-in server and PHP 8.2 or later."
    exit 77
fi

cd "$(dirname "$0")/../../frameworks/symfony"
if command -v composer >/dev/null; then
    composer=(composer)
else
    tmp=$(mktemp -d)
    trap 'rm -f "$tmp/composer.phar"; rmdir "$tmp"' EXIT
    curl --fail --silent --show-error --location --compressed --retry 2 \
        https://getcomposer.org/download/2.11.3/composer.phar -o "$tmp/composer.phar" || exit 1
    echo "04f8b003da4e3a2459056591fbfebd02b4dc3e5adeb158616b90cf55a65113ec  $tmp/composer.phar" | sha256sum --check
    composer=(php "$tmp/composer.phar")
fi

AIKIDO_DISABLE=1 "${composer[@]}" install --no-interaction --no-plugins --no-scripts
php warm_cache.php
