{
  description = "Pyrin Code Generator";

  inputs = {
    nixpkgs.url      = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url  = "github:numtide/flake-utils";

    versionctl.url = "github:nanoteck137/versionctl/0.3.0";
  };

  outputs = { self, nixpkgs, flake-utils, ... }@inputs:
    flake-utils.lib.eachDefaultSystem (system:
      let
        overlays = [];
        pkgs = import nixpkgs {
          inherit system overlays;
        };

        version = pkgs.lib.strings.fileContents "${self}/version";
        fullVersion = ''${version}-${self.dirtyShortRev or self.shortRev or "dirty"}'';

        pyrin = pkgs.buildGoModule {
          pname = "pyrin";
          version = fullVersion;
          src = ./.;
          subPackages = ["cmd/pyrin"];

          ldflags = [
            "-X github.com/nanoteck137/pyrin/cmd/pyrin/cli.Version=${version}"
            "-X github.com/nanoteck137/pyrin/cmd/pyrin/cli.Commit=${self.dirtyRev or self.rev or "no-commit"}"
          ];

          vendorHash = "sha256-Hjs3JLRwBiHk9oIsKppbmThqyWyLrQkBAEpzzVmaj4k=";
        };
      in
      {
        packages.default = pyrin;
        packages.pyrin = pyrin;

        devShells.default = pkgs.mkShell {
          buildInputs = with pkgs; [
            go
            gopls
            just

            inputs.versionctl.packages.${system}.default
          ];
        };
      }
    );
}
