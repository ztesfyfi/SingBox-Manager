# Linux systemd deployment

This deployment is intentionally isolated from any existing `sing-box.service`, Hiddify, or other proxy manager. It creates and controls only `singbox-manager-core.service`.

## Requirements

- Linux with systemd and polkit.
- A sing-box binary installed at `/usr/bin/sing-box`.
- Go 1.23+ to build the manager API, or a prebuilt compatible Linux binary.
- Run the installation commands as root.

## 1. Create dedicated users and directories

```sh
groupadd --system singbox-core
useradd --system --no-create-home --home-dir /var/lib/singbox-manager --shell /usr/sbin/nologin --user-group singbox-manager
useradd --system --no-create-home --home-dir /var/lib/singbox-manager-core --shell /usr/sbin/nologin --gid singbox-core singbox-core
usermod -aG singbox-core singbox-manager

install -d -o singbox-manager -g singbox-core -m 0750 /etc/singbox-manager
install -d -o singbox-manager -g singbox-manager -m 0700 /var/lib/singbox-manager
```

If either group or user already exists, inspect it and skip only the corresponding creation command. Do not change ownership of unrelated Hiddify or system sing-box directories.

## 2. Create a bootstrap config

The transaction intentionally requires an existing regular config file and its SHA-256 before it will replace anything. Create this minimal initial file:

```sh
cat >/etc/singbox-manager/sing-box.json <<'JSON'
{
  "log": { "level": "info" },
  "inbounds": [],
  "outbounds": [
    { "type": "direct", "tag": "direct" }
  ],
  "route": { "final": "direct" }
}
JSON
chown singbox-manager:singbox-core /etc/singbox-manager/sing-box.json
chmod 0640 /etc/singbox-manager/sing-box.json
/usr/bin/sing-box check -c /etc/singbox-manager/sing-box.json
```

Do not point this file at an existing Hiddify or system sing-box configuration.

## 3. Build and install the API

From the repository:

```sh
cd backend
go build -o /usr/local/bin/singbox-manager ./cmd/server
chmod 0755 /usr/local/bin/singbox-manager
```

If building elsewhere, copy the resulting binary to `/usr/local/bin/singbox-manager` and set mode `0755`.

## 4. Install units and the narrowly scoped polkit rule

```sh
install -m 0644 deploy/systemd/singbox-manager-core.service /etc/systemd/system/
install -m 0644 deploy/systemd/singbox-manager.service /etc/systemd/system/
install -m 0644 deploy/polkit/50-singbox-manager-core.rules /etc/polkit-1/rules.d/
systemctl daemon-reload
```

The polkit rule grants the `singbox-manager` user permission to restart only `singbox-manager-core.service`. If polkit is unavailable or denies the request, apply fails safely and attempts to restore the previous config.

## 5. Start the dedicated services

```sh
systemctl enable --now singbox-manager-core.service
systemctl enable --now singbox-manager.service
systemctl status singbox-manager-core.service singbox-manager.service
```

The API listens only on `127.0.0.1:8080`. Configure Caddy or another trusted reverse proxy separately if remote browser access is needed. Do not expose port 8080 directly to the public internet. The systemd unit trusts only loopback as a reverse proxy by default (`SINGBOX_MANAGER_TRUSTED_PROXIES=127.0.0.1/32,::1/128`). The API uses `X-Forwarded-For` and `X-Forwarded-Proto` only when the direct peer is inside this explicit trusted-proxy list. If the proxy runs elsewhere, replace the list with its exact IP/CIDR; never trust all networks or accept forwarded headers from public clients. The systemd unit trusts only loopback as a reverse proxy by default (`SINGBOX_MANAGER_TRUSTED_PROXIES=127.0.0.1/32,::1/128`). The API uses `X-Forwarded-For` and `X-Forwarded-Proto` only when the direct peer is inside this explicit trusted-proxy list. If the proxy runs elsewhere, replace the list with its exact IP/CIDR; never trust all networks or accept forwarded headers from public clients.

## 6. Apply a managed configuration

1. Create an inbound, generate its REALITY credentials, create client entries, and generate each entry UUID using the authenticated API.
2. Call `POST /api/v1/sing-box/managed/preview`.
3. Confirm `valid=true` and record both `active_config_sha256` and `config_sha256`.
4. Call `POST /api/v1/sing-box/managed/apply` with JSON fields `expected_active_sha256` and `expected_candidate_sha256` set to those exact values.
5. Confirm `applied=true` and check the dedicated unit status.

The apply operation validates the generated candidate with the installed sing-box binary, checks the active config digest, creates a private backup, atomically replaces the config while preserving ownership and permissions, restarts only the dedicated core unit, and checks service/config health. On activation or health failure it restores the backup and reactivates the previous config.

## Safety boundaries

- Never substitute `sing-box.service` for `singbox-manager-core.service`.
- Never reuse Hiddify's config path or service unit.
- Existing listeners are checked before enabling managed inbounds; port conflicts are hard failures.
- Backups are stored beside the managed config and are not automatically deleted.
- This deployment does not install, stop, migrate, or modify Hiddify.

## Caddy reverse proxy example (subscription token protection)

Copy/adapt `deploy/Caddyfile.example`. The API is expected to remain bound to loopback. The example masks the 43-character base64url bearer token in request URI logs and supports an optional allow-list for the public subscription endpoint. Do not expose the raw token in analytics, CDN logs, tracing, or error reports either.

For IP restrictions, edit the example's `remote_ip` CIDRs to your own trusted client ranges. For geographic restrictions, enforce policy at a trusted CDN/WAF edge; do not trust caller-supplied country headers. If using Cloudflare, configure trusted proxy handling and firewall origin access so clients cannot spoof edge headers.

The app rate-limits each subscription token to 30 requests/minute using SQLite state shared across API restarts. This is not an IP-based abuse control; combine it with edge limits and allow-lists where appropriate.

### Caddyfile example

Replace the example CIDR with the actual client allow-list. Remove the `@subscription_denied` matcher and its `respond` directive if subscriptions should be public (the token remains the bearer credential). The filter masks the token in the request URI before it reaches the access log.

```caddyfile
{
    admin off
}

:443 {
    @subscription_denied {
        path_regexp subscription ^/sub/[A-Za-z0-9_-]{43}$
        not remote_ip 203.0.113.0/24
    }
    respond @subscription_denied "Forbidden" 403

    log {
        output file /var/log/caddy/singbox-manager-access.log
        format filter {
            wrap json
            fields {
                request>uri replace {
                    re /sub/[A-Za-z0-9_-]{43} /sub/[REDACTED]
                }
            }
        }
    }

    reverse_proxy 127.0.0.1:8080
}
```

The API's per-token limiter is 30 requests/minute and is now stored in SQLite, shared across API restarts. It is not a per-IP limit. For geographic policy, use a trusted CDN/WAF and restrict origin access to that provider; never trust arbitrary client-supplied country headers.
