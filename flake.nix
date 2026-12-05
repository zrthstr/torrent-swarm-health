{
  description = "torrent-swarm-health: source-agnostic torrent swarm health monitor";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: rec {
        swarmhealth = pkgs.buildGoModule {
          pname = "swarmhealth";
          version = "0.1.0";
          src = self;
          vendorHash = nixpkgs.lib.fakeHash;
          subPackages = [ "cmd/swarmhealth" ];
          env.CGO_ENABLED = "0";
          ldflags = [ "-s" "-w" ];
          meta = {
            description = "Source-agnostic torrent swarm health monitor";
            mainProgram = "swarmhealth";
          };
        };
        default = swarmhealth;
      });

      nixosModules.swarmhealth = import ./nix/module.nix self;
      nixosModules.default = self.nixosModules.swarmhealth;

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell { packages = [ pkgs.go pkgs.gopls ]; };
      });
    };
}
