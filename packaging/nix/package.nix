{ lib, buildGoModule, pkg-config, wrapGAppsHook4, installShellFiles
, gtk4, gtk4-layer-shell, gobject-introspection, version }:

buildGoModule {
  pname = "nzlauncher";
  inherit version;
  src = lib.cleanSource ../..;
  vendorHash = "sha256-Yr0kanBQJ9Q/z+pKsZR9KVWi2c70eYIw6IUqzmhv6zg=";

  subPackages = [ "cmd/nzlauncher" "cmd/nzlauncher-gtk" ];
  ldflags = [ "-s" "-w" "-X main.version=${version}" ];
  nativeBuildInputs = [ pkg-config wrapGAppsHook4 installShellFiles gobject-introspection ];
  buildInputs = [ gtk4 gtk4-layer-shell ];
  # the tests look at the machine they run on, CI runs them
  doCheck = false;

  postInstall = ''
    $out/bin/nzlauncher man > nzlauncher.1
    installManPage nzlauncher.1
    installShellCompletion --cmd nzlauncher \
      --zsh <($out/bin/nzlauncher completion zsh) \
      --bash <($out/bin/nzlauncher completion bash) \
      --fish <($out/bin/nzlauncher completion fish)
    cp -r packaging/desktop/share $out/
    install -Dm644 packaging/systemd/nzlauncher.service -t $out/lib/systemd/user
    substituteInPlace $out/lib/systemd/user/nzlauncher.service --replace-fail /usr/bin $out/bin
  '';

  meta = {
    description = "Launcher for Wayland that takes plain English and learns how you use it";
    homepage = "https://github.com/tuklu/nZlauncher";
    license = lib.licenses.mit;
    platforms = lib.platforms.linux;
    mainProgram = "nzlauncher";
  };
}
