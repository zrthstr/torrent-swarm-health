# Deploying swarmhealth

Two supported paths:

- **NixOS (declarative)** — add this flake as an input and enable the module.
  Recommended for a NixOS host.
- **Native** — a static binary + systemd timers + nginx, on any Linux.

Both run the same thing: `populate` (discover torrents) on a daily timer,
`scrape` + `output` (probe swarm health, render) on an hourly timer, and nginx
serving the generated static page with basic auth.

Target layout (native):

```
/usr/local/bin/swarmhealth              the binary
/etc/swarmhealth/config.json            configuration
/var/lib/swarmhealth/                   StateDirectory (systemd-managed, user swarmhealth)
/var/lib/swarmhealth/state.db           SQLite state
/var/lib/swarmhealth/public/            generated index.html + torrents.json
```

## NixOS (flake + module)

The flake exposes `packages.<system>.swarmhealth` (the binary) and
`nixosModules.swarmhealth` (the service).

```nix
{
  inputs.swarmhealth.url = "github:zrthstr/torrent-swarm-health";

  outputs = { self, nixpkgs, swarmhealth, ... }: {
    nixosConfigurations.myvm = nixpkgs.lib.nixosSystem {
      system = "x86_64-linux";
      modules = [
        swarmhealth.nixosModules.swarmhealth
        {
          services.swarmhealth = {
            enable = true;
            nginx = {
              enable = true;
              listenAddress = "127.0.0.1";   # set to the VM's internal address
              listenPort = 8193;
              basicAuthFile = "/etc/nginx/swarmhealth.htpasswd";
            };
          };
        }
      ];
    };
  };
}
```

The module creates the `swarmhealth` system user/group, both timers, the
StateDirectory, and (when `nginx.enable`) an nginx virtual host serving
`/var/lib/swarmhealth/public`. Override `services.swarmhealth.settings` to change
collections, store path, concurrency, etc. — it is rendered to `config.json` in
the store.

Recommended: mirror every collection to disk once, feed the DB from that local
copy, and health-scrape only a subset:

```nix
services.swarmhealth = {
  mirror = {
    enable = true;
    path = "/var/lib/swarmhealth/mirror";   # on the persistent state volume
    schedule = "daily";
    concurrency = 16;                        # parallel downloads
  };
  populateFromMirror = true;                 # populate reads mirror (file://), not the network
  scrape = {
    collections = [ "scimag" ];              # health-probe only these; DB still holds all
    limit = 0;                               # 0 = no cap
  };
};
```

With this, `swarmhealth-mirror` downloads every `.torrent` into `path`
(concurrently, skipping files already present), `populate` parses the whole
local mirror into the DB (disk-speed, every infohash), and `scrape` probes
tracker/DHT health for just the chosen collections. `populateFromMirror`
defaults to the value of `mirror.enable`; an empty `scrape.collections` scrapes
everything.

### vendorHash

`flake.nix` ships `vendorHash = lib.fakeHash` as a placeholder because the real
hash can only be produced by Nix. On the first build you will get a hash
mismatch that prints the correct value:

```
nix build github:zrthstr/torrent-swarm-health#swarmhealth
# error: hash mismatch ... got: sha256-XXXX...
```

Copy the `got:` value into `flake.nix`'s `vendorHash` and rebuild. It only
changes when `go.mod`/`go.sum` change. (Requires a Go toolchain new enough for
the `go` directive in `go.mod`; override `buildGoModule`'s `go` if nixpkgs' default
is older.)

## Native

### Build

```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' \
    -o swarmhealth ./cmd/swarmhealth
```

Produces a statically linked binary (pure-Go SQLite via modernc.org/sqlite).

### Install (needs sudo)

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

### nginx

```
# basic-auth user (needs apache htpasswd; otherwise use: openssl passwd -apr1)
sudo htpasswd -c /etc/nginx/swarmhealth.htpasswd <username>

sudo install -m0644 deploy/nginx-swarmhealth.conf /etc/nginx/conf.d/swarmhealth.conf
sudo nginx -t && sudo systemctl reload nginx
```

The drop-in listens on `127.0.0.1:8193` as a placeholder; set `listen` to the
host's own address and reload.

## Notes

- All health probing is outbound (tracker scrapes + DHT queries). Behind a NAT,
  inbound DHT reachability is not expected; this does not affect scraping.
- `concurrency` in config.json controls parallel probes. Each probe may open a
  short-lived UDP socket per tracker; 16 is a safe default.
- State and output live under the systemd StateDirectory, so they survive
  restarts and are owned by the swarmhealth user; nginx reads the 0755 public dir.
