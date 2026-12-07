# Proxy settings

We'll automatically use the `x-forwarded-for` header to determine the client's IP address when behind a proxy.

If you're publicly exposing your server without a load balancer in front of it, you should set the `AIKIDO_TRUST_PROXY` env var to `false` to ensure that the correct IP address is used. Otherwise, someone could potentially spoof their IP address by adding the above header and thus bypassing the rate limiting.

If you need to use a different header to determine the client's IP address, you can set the `AIKIDO_CLIENT_IP_HEADER` environment variable to the name of that header. This will override the default `x-forwarded-for` header.

For example, for DigitalOcean App Platform:

```bash
AIKIDO_CLIENT_IP_HEADER=do-connecting-ip
```

## Choosing which proxies to trust

`AIKIDO_TRUST_PROXY` supports the following values:

| Value | Behavior |
| --- | --- |
| Unset or `true` | Scan the configured client-IP header from right to left and use the first valid public IP. |
| `false` or `0` | Ignore the header and use the connection's remote address. |
| A positive integer, such as `2` | Use exactly the second entry from the right. Private IPs are accepted. If that entry is missing or invalid, use the remote address. |
| IP addresses or CIDR ranges, separated by commas | Read the header only if the remote address matches a trusted range. Scan right to left, skipping trusted proxies, private IPs, and invalid entries. |

For example, to trust a private load balancer and a public proxy:

```bash
AIKIDO_TRUST_PROXY="10.0.0.0/8,203.0.113.0/24"
```

Replace the example ranges with the addresses of your own proxies. A request from any other remote address uses that address and ignores the header. If no valid client IP is found in the header, Zen also falls back to the remote address.

Leave the setting at `true` only when your proxy chain uses private addresses. If a proxy has a public address, configure its IP ranges or the exact number of header entries to trust. Otherwise, Zen may treat that proxy's public IP as the client IP. A fixed hop count requires every request to follow the same proxy path.

Empty header entries still count in hop-count mode. For example, with `AIKIDO_TRUST_PROXY=2`, the header `8.8.8.8,,9.9.9.9` has an invalid second entry, so Zen uses the remote address.

Unrecognized settings disable header trust. In an IP/CIDR list, invalid entries are ignored while valid entries still apply. Zen logs a warning the first time it encounters an invalid setting.

## Upgrading existing configurations

Header chains are now scanned from right to left instead of left to right. Multi-proxy setups may therefore resolve a different client IP.

`AIKIDO_TRUST_PROXY=1` means one hop and can select a private IP. Use `true` for the default behavior that skips private addresses.
