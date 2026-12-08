<?php

/**
 * IDE stub for the Aikido Zen PHP extension.
 *
 * Copy this file into your own project, then set it up:
 *
 * PHPStorm:
 * No setup needed, as long as this file is in an indexed project folder.
 *
 * PHPStan:
 * Add it to `scanFiles` in phpstan.neon.
 *
 * Psalm:
 * Add it under `<stubs>` in psalm.xml. Not `<projectFiles>`: Psalm can't
 * resolve namespaced functions declared there.
 */

namespace {
    if (extension_loaded('aikido')) {
        return;
    }

    /**
     * Returned by `\aikido\should_block_request()`.
     */
    class AikidoBlockRequestStatus
    {
        /** Should this request be blocked? */
        public bool $block = false;

        /** Why it's blocked, e.g. "blocked" or "ratelimited". Empty if not blocked. */
        public string $type = '';

        /** What triggered it, e.g. "user", "ip" or "group". Empty if not blocked. */
        public string $trigger = '';

        /** Human-readable reason for the block. */
        public string $description = '';

        /** IP address of the request, if known. */
        public string $ip = '';

        /** User-Agent of the request, if known. */
        public string $user_agent = '';

        /** Seconds to wait before retrying; null when not rate limited. */
        public ?int $retry_after = null;
    }

    /**
     * Returned by `\aikido\should_whitelist_request()`.
     */
    class AikidoWhitelistRequestStatus
    {
        /** Is this request whitelisted? */
        public bool $whitelisted = false;

        /** Type of whitelist that matched. Empty if not whitelisted. */
        public string $type = '';

        /** What triggered it, e.g. "ip". Empty if not whitelisted. */
        public string $trigger = '';

        /** Human-readable reason for the whitelist match. */
        public string $description = '';

        /** IP address of the request, if known. */
        public string $ip = '';
    }
}

namespace aikido {

    /**
     * Sets the current user. Used for rate limiting and shown in the dashboard.
     *
     * @param string $id User ID.
     * @param string $name Optional, shown in the dashboard.
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/user.md
     */
    function set_user(string $id, string $name = ''): bool
    {
    }

    /**
     * Sends a custom event to Aikido. Playbooks can act on it, for example
     * to block an IP address.
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/track.md
     */
    function track(string $event_name): bool
    {
    }

    /**
     * Checks whether the current request should be blocked (user blocked,
     * or rate limit hit). Call after `set_user()`.
     *
     * Returns null outside of an HTTP request, e.g. in CLI.
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/should_block_request.md
     */
    function should_block_request(): ?\AikidoBlockRequestStatus
    {
    }

    /**
     * Checks whether the current request is whitelisted, based on IP.
     *
     * Returns null outside of an HTTP request, e.g. in CLI.
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/should_whitelist_request.md
     */
    function should_whitelist_request(): ?\AikidoWhitelistRequestStatus
    {
    }

    /**
     * Sets the Aikido token from PHP code, instead of an env var or ini setting.
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/token-setup-php.md
     */
    function set_token(string $token): bool
    {
    }

    /**
     * Groups the current request for rate limiting, e.g. by team or company,
     * instead of by individual user or IP.
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/user.md
     */
    function set_rate_limit_group(string $group): bool
    {
    }

    /**
     * Registers a custom route parameter, e.g. so "/posts/aikido-123" gets
     * recognized as "/posts/:tenant" instead of a literal path.
     *
     * @param string $param Parameter name, must match [a-zA-Z_]+.
     * @param string $regex Can contain placeholders like {digits} or {alpha}.
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/register-param-matcher.md
     */
    function register_param_matcher(string $param, string $regex): bool
    {
    }

    /**
     * Pass the router's configured path after matching the current request.
     * Zen uses the template to group requests in route discovery.
     */
    function set_route_template(string $path): bool
    {
    }

    /**
     * Call at the start of each request when running in a persistent worker
     * (FrankenPHP worker mode, Laravel Octane).
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/frankenphp-worker.md
     */
    function worker_rinit(): bool
    {
    }

    /**
     * Call at the end of each request when running in a persistent worker
     * (FrankenPHP worker mode, Laravel Octane).
     *
     * @see https://github.com/AikidoSec/firewall-php/blob/main/docs/frankenphp-worker.md
     */
    function worker_rshutdown(): bool
    {
    }
}
