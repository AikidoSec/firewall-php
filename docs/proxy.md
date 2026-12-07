# Proxy settings

Zen automatically reads the `x-forwarded-for` header to determine the client's IP address when running behind a proxy. If you're publicly exposing your server without a load balancer in front of it, you should set the `AIKIDO_TRUST_PROXY` env var to `false` to ensure that the correct IP address is used. Otherwise, someone could potentially spoof their IP address by adding the above header and thus bypassing the rate limiting.

If you need to use a different header to determine the client's IP address, you can set the `AIKIDO_CLIENT_IP_HEADER` environment variable to the name of that header. This will override the default `x-forwarded-for` header.

```bash
# For DigitalOcean App Platform
AIKIDO_CLIENT_IP_HEADER=do-connecting-ip
```

## Advanced proxy trust configuration

The `AIKIDO_TRUST_PROXY` environment variable controls whether Zen reads the IP header at all, and how it selects the client IP from it.

| Value                              | Behavior                                                                                                                                                                                                                                                                                                                                                                                        |
| ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| _(not set)_ or `true`              | **Default.** Trust the header and use the first non-private IP found, scanning from right to left. Suitable for most deployments behind a reverse proxy.                                                                                                                                                                                                                                        |
| `false`                            | Ignore the header entirely and always use the remote address of the request socket. Use this when your server is directly exposed to the internet without a proxy in front of it.                                                                                                                                                                                                               |
| `1.2.3.4/32, …` _(CIDR notation)_  | Only trusted if the request's remote address matches one of the specified CIDR ranges; otherwise the header is ignored and the remote address is used. When trusted, use the first non-private IP that does not belong to any of the specified CIDR ranges, scanning from right to left. Multiple ranges can be separated by commas. Use this when your proxies have known public IP addresses. |
| `1`, `2`, … _(positive integer n)_ | Trust the header and use the _n_-th IP from the right (1 = rightmost). Use this when a fixed number of trusted proxies are in front of your server. Private IPs are not skipped.                                                                                                                                                                                                                    |

> [!WARNING]
> In the default mode (`true` or not set), Zen picks the rightmost **non-private** IP in the header. If that address belongs to a proxy, Zen will use the proxy's IP as the client's. Use CIDR ranges or a fixed hop count to skip public proxy addresses in the header.

## How the client IP is selected

Proxies append the address they received the connection from to `x-forwarded-for`. Zen reads from right to left because clients can supply entries at the start of the header.

## Choosing a mode

You can use the following flowchart to determine which mode is appropriate for your deployment:

```mermaid
flowchart TD
    A{"Can clients connect to your app<br/>directly, without a proxy?"}
    A -->|Yes| F["<code>AIKIDO_TRUST_PROXY=false</code>"]
    A -->|No| B{"Does the header contain<br/>public proxy IPs?"}
    B -->|No| D["Leave <code>AIKIDO_TRUST_PROXY</code> unset"]
    B -->|Yes| C{"Do you know the IP addresses or<br/>ranges of your proxies?"}
    C -->|Yes| G["<code>AIKIDO_TRUST_PROXY=192.0.2.0/24</code><br/>(CIDR ranges or single IPs, comma separated)"]
    C -->|No| H["Use <code>AIKIDO_TRUST_PROXY=n</code><br/>only if every request uses n trusted proxies"]

    classDef node_ stroke:#6551f3,stroke-width:1.5px
    classDef default_ stroke:#6551f3,stroke-width:4px
    class A,B,C,F,G,H node_
    class D default_
    linkStyle default stroke:#6551f3,stroke-width:1.5px
    linkStyle 1,2 stroke:#6551f3,stroke-width:3px
```
