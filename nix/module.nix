self:
{ config, lib, pkgs, ... }:
let
  cfg = config.services.swarmhealth;
  jsonFormat = pkgs.formats.json { };
  effectiveSettings = cfg.settings
    // {
      health = (cfg.settings.health or { }) // { dht_nodes_path = cfg.dhtNodesPath; };
      daemon = { interval_sec = cfg.daemon.interval; };
    }
    // lib.optionalAttrs cfg.mirror.enable {
      mirror = { dir = cfg.mirror.path; concurrency = cfg.mirror.concurrency; };
      populate = { from_mirror = cfg.populateFromMirror; };
    }
    // lib.optionalAttrs (cfg.scrape.collections != [ ] || cfg.scrape.limit != 0) {
      scrape = { collections = cfg.scrape.collections; limit = cfg.scrape.limit; };
    };
  configFile =
    if cfg.configFile != null
    then cfg.configFile
    else jsonFormat.generate "swarmhealth-config.json" effectiveSettings;
  hardening = {
    Type = "oneshot";
    User = cfg.user;
    Group = cfg.group;
    StateDirectory = "swarmhealth";
    StateDirectoryMode = "0755";
    NoNewPrivileges = true;
    ProtectSystem = "strict";
    ProtectHome = true;
    PrivateTmp = true;
    PrivateDevices = true;
    ProtectKernelTunables = true;
    ProtectControlGroups = true;
    RestrictAddressFamilies = [ "AF_UNIX" "AF_INET" "AF_INET6" "AF_NETLINK" ];
    RestrictNamespaces = true;
    LockPersonality = true;
    MemoryMax = "1G";
    CPUQuota = "150%";
  };
in
{
  options.services.swarmhealth = {
    enable = lib.mkEnableOption "torrent swarm health monitor";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.swarmhealth;
      defaultText = lib.literalExpression "swarmhealth flake package for the host platform";
      description = "The swarmhealth package to run.";
    };

    user = lib.mkOption {
      type = lib.types.str;
      default = "swarmhealth";
      description = "User the services run as.";
    };

    group = lib.mkOption {
      type = lib.types.str;
      default = "swarmhealth";
      description = "Group the services run as.";
    };

    settings = lib.mkOption {
      type = jsonFormat.type;
      description = "Contents of config.json, rendered to the Nix store.";
      default = {
        source = {
          type = "httpindex";
          params = {
            timeout_sec = 30;
            collections = {
              libgen = { url = "https://libgen.li/torrents/libgen/"; };
              fiction = { url = "https://libgen.li/torrents/fiction/"; };
              scimag = { url = "https://libgen.li/torrents/scimag/"; };
              comics = { url = "https://libgen.li/torrents/comics/"; };
            };
          };
        };
        health = {
          tracker_timeout_sec = 5;
          dht_enabled = true;
          dht_timeout_sec = 15;
          concurrency = 16;
        };
        store = {
          type = "sqlite";
          path = "/var/lib/swarmhealth/state.db";
        };
        output = {
          json = "/var/lib/swarmhealth/public/torrents.json";
          html = "/var/lib/swarmhealth/public/index.html";
        };
      };
    };

    configFile = lib.mkOption {
      type = lib.types.nullOr lib.types.path;
      default = null;
      description = "If set, use this config file verbatim instead of `settings`.";
    };

    refreshSchedule = lib.mkOption {
      type = lib.types.str;
      default = "hourly";
      description = "systemd OnCalendar for the scrape + output timer (ignored when daemon.enable is true).";
    };

    dhtNodesPath = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/swarmhealth/dht-nodes.dat";
      description = "File the DHT routing table is persisted to and reloaded from, so scrapes start warm instead of cold-bootstrapping.";
    };

    daemon = {
      enable = lib.mkEnableOption "running swarmhealth as a long-lived daemon (scrape + output on a loop, one warm DHT node) instead of the oneshot refresh timer";

      interval = lib.mkOption {
        type = lib.types.ints.positive;
        default = 3600;
        description = "Seconds between scrape+output cycles in daemon mode.";
      };
    };

    populateSchedule = lib.mkOption {
      type = lib.types.str;
      default = "daily";
      description = "systemd OnCalendar for the populate timer.";
    };

    nginx = {
      enable = lib.mkEnableOption "serving the generated output over nginx";

      listenAddress = lib.mkOption {
        type = lib.types.str;
        default = "127.0.0.1";
        description = "Address nginx binds to.";
      };

      listenPort = lib.mkOption {
        type = lib.types.port;
        default = 8193;
        description = "Port nginx binds to.";
      };

      basicAuthFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "htpasswd file for basic auth; null disables auth.";
      };
    };

    mirror = {
      enable = lib.mkEnableOption "mirroring every .torrent from the source onto disk";

      path = lib.mkOption {
        type = lib.types.str;
        default = "/var/lib/swarmhealth/mirror";
        description = "Directory the mirror writes .torrent files into.";
      };

      schedule = lib.mkOption {
        type = lib.types.str;
        default = "daily";
        description = "systemd OnCalendar for the mirror timer.";
      };

      concurrency = lib.mkOption {
        type = lib.types.ints.positive;
        default = 16;
        description = "Parallel .torrent downloads during a mirror run.";
      };
    };

    populateFromMirror = lib.mkOption {
      type = lib.types.bool;
      default = cfg.mirror.enable;
      defaultText = lib.literalExpression "config.services.swarmhealth.mirror.enable";
      description = ''
        Have `populate` read the local mirror directory (file://, disk-speed)
        instead of fetching from the network source. Every .torrent in the
        mirror is parsed into the DB, one localdir collection per mirror subdir.
      '';
    };

    scrape = {
      collections = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [ ];
        example = [ "scimag" ];
        description = "Only health-scrape torrents in these collections; empty means all.";
      };

      limit = lib.mkOption {
        type = lib.types.ints.unsigned;
        default = 0;
        description = "Cap the number of torrents scraped per run; 0 means no cap.";
      };
    };
  };

  config = lib.mkIf cfg.enable {
    users.users = lib.mkIf (cfg.user == "swarmhealth") {
      swarmhealth = {
        isSystemUser = true;
        group = cfg.group;
        home = "/var/lib/swarmhealth";
      };
    };

    users.groups = lib.mkIf (cfg.group == "swarmhealth") {
      swarmhealth = { };
    };

    systemd.services.swarmhealth-populate = {
      description = "swarmhealth enumerate source and ingest torrent metadata";
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      serviceConfig = hardening // {
        ExecStart = "${lib.getExe cfg.package} -config ${configFile} populate";
      };
    };

    systemd.services.swarmhealth-refresh = {
      description = "swarmhealth scrape trackers/DHT and render output";
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      serviceConfig = hardening // {
        ExecStart = [
          "${lib.getExe cfg.package} -config ${configFile} scrape"
          "${lib.getExe cfg.package} -config ${configFile} output"
        ];
      };
    };

    systemd.services.swarmhealth-daemon = lib.mkIf cfg.daemon.enable {
      description = "swarmhealth daemon (scrape + output loop, warm persistent DHT)";
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      wantedBy = [ "multi-user.target" ];
      serviceConfig = hardening // {
        Type = "simple";
        Restart = "always";
        RestartSec = 30;
        ExecStart = "${lib.getExe cfg.package} -config ${configFile} daemon";
      };
    };

    systemd.services.swarmhealth-mirror = lib.mkIf cfg.mirror.enable {
      description = "swarmhealth mirror every .torrent from the source onto disk";
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      serviceConfig = hardening // {
        ExecStart = "${lib.getExe cfg.package} -config ${configFile} mirror";
      };
    };

    systemd.timers.swarmhealth-populate = {
      description = "swarmhealth populate (discover new torrents)";
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnCalendar = cfg.populateSchedule;
        RandomizedDelaySec = 3600;
        Persistent = true;
      };
    };

    systemd.timers.swarmhealth-refresh = lib.mkIf (!cfg.daemon.enable) {
      description = "swarmhealth refresh (scrape + output)";
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnCalendar = cfg.refreshSchedule;
        RandomizedDelaySec = 300;
        Persistent = true;
      };
    };

    systemd.timers.swarmhealth-mirror = lib.mkIf cfg.mirror.enable {
      description = "swarmhealth mirror torrents";
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnCalendar = cfg.mirror.schedule;
        RandomizedDelaySec = 3600;
        Persistent = true;
      };
    };

    services.nginx = lib.mkIf cfg.nginx.enable {
      enable = true;
      virtualHosts.swarmhealth = {
        listen = [{ addr = cfg.nginx.listenAddress; port = cfg.nginx.listenPort; }];
        root = "/var/lib/swarmhealth/public";
        locations."/" = {
          index = "index.html";
          tryFiles = "$uri $uri/ =404";
          basicAuthFile = lib.mkIf (cfg.nginx.basicAuthFile != null) cfg.nginx.basicAuthFile;
        };
      };
    };
  };
}
