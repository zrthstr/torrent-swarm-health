# Deploying swarmhealth on f0-server

Native static binary + systemd timers + nginx serving the static output, matching
the host's conventions (no Docker; nginx drop-in on the LAN IP with basic auth).

Target layout:

```
/usr/local/bin/swarmhealth              the binary
/etc/swarmhealth/config.json            configuration
/var/lib/swarmhealth/                   StateDirectory (systemd-managed, user swarmhealth)
/var/lib/swarmhealth/state.db           SQLite state
/var/lib/swarmhealth/public/            generated index.html + torrents.json
```

Serving: `http://10.222.10.87:8193/` (LAN only, HTTP, basic auth). Port 8193 was
chosen because 8192 is taken by pi-web.

## Build

```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' \
    -o swarmhealth ./cmd/swarmhealth
```

Produces a statically linked binary (pure-Go SQLite via modernc.org/sqlite).

## Install (needs sudo)

```
# 1. service account
sudo useradd --system --no-create-home --shell /usr/bin/nologin swarmhealth

# 2. binary
sudo install -m0755 swarmhealth /usr/local/bin/swarmhealth

# 3. config
sudo install -d -m0755 /etc/swarmhealth
sudo install -m0644 deploy/config.json /etc/swarmhealth/config.json

# 4. units
sudo install -m0644 deploy/swarmhealth-*.service deploy/swarmhealth-*.timer \
    /etc/systemd/system/
sudo systemctl daemon-reload

# 5. first ingest (populates the DB; the refresh timer needs rows to scrape)
sudo systemctl start swarmhealth-populate.service
journalctl -u swarmhealth-populate.service -f

# 6. enable timers
sudo systemctl enable --now swarmhealth-populate.timer swarmhealth-refresh.timer

# 7. produce the first output now
sudo systemctl start swarmhealth-refresh.service
```

## nginx

```
# basic-auth user (needs apache htpasswd; otherwise use: openssl passwd -apr1)
sudo htpasswd -c /etc/nginx/swarmhealth.htpasswd <username>

sudo install -m0644 deploy/nginx-swarmhealth.conf /etc/nginx/conf.d/swarmhealth.conf
sudo nginx -t && sudo systemctl reload nginx
```

Then browse `http://10.222.10.87:8193/`.

## Notes

- All health probing is outbound (tracker scrapes + DHT queries). The host is
  behind a LAN NAT, so inbound DHT reachability is not expected; this does not
  affect scraping.
- `concurrency` in config.json controls parallel probes. Each probe may open a
  short-lived UDP socket per tracker; 16 is a safe default.
- State and output live under the systemd StateDirectory, so they survive
  restarts and are owned by the swarmhealth user; nginx (http) reads the 0755
  public dir.
- To change the served port, edit `listen` in the nginx drop-in and reload.
