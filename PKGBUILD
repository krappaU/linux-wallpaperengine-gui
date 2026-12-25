# Maintainer: AzPepoze <azpepoze@gmail.com>

pkgname=linux-wallpaperengine-gui-krappau-git
_pkgname=linux-wallpaperengine-gui
pkgver=r1.0000000
pkgrel=1
pkgdesc="GUI for linux-wallpaperengine using Go(Backend) and Electron(Frontend)"
arch=('x86_64')
url="https://github.com/krappaU/linux-wallpaperengine-gui"
license=('GPL-3.0-only')

depends=(
    'linux-wallpaperengine'
    'gtk3'
    'nss'
    'libxss'
    'alsa-lib'
    'libayatana-appindicator'
    'xorg-xrandr'
)

optdepends=(
    'awww: show a still image of the wallpaper while it is paused (otherwise the engine is frozen)'
)

makedepends=(
    'git'
    'bun'
    'go'
    'python'
)

# Installs to the same paths as the original packages, so only one of them can
# be installed at a time.
provides=("$_pkgname")
conflicts=("$_pkgname" "${_pkgname}-git" "${_pkgname}-bin")

# Built from the local working tree next to this PKGBUILD (uncommitted changes
# included), not from a fresh clone. Files git ignores are not copied.
source=()
sha256sums=()

_setup_go_env() {
    local _golang_workspace_path="$srcdir/go"
    local _golang_module_cache_path="$srcdir/go/pkg/mod"
    local _golang_build_cache_path="$srcdir/go-build"

    mkdir -p \
        "$_golang_workspace_path/bin" \
        "$_golang_module_cache_path" \
        "$_golang_build_cache_path"

    export GOPATH="$_golang_workspace_path"
    export GOMODCACHE="$_golang_module_cache_path"
    export GOCACHE="$_golang_build_cache_path"

    if [[ " ${GOFLAGS:-} " != *" -modcacherw "* ]]; then
        export GOFLAGS="${GOFLAGS:+${GOFLAGS} }-modcacherw"
    fi

    export PATH="${GOPATH}/bin:${PATH}"
}

pkgver() {
    printf "r%s.%s" \
        "$(git -C "$startdir" rev-list --count HEAD)" \
        "$(git -C "$startdir" rev-parse --short HEAD)"
}

prepare() {
    # Fresh copy of the tracked and untracked-but-not-ignored files, so files
    # deleted in the working tree do not linger from an earlier build.
    rm -rf "$srcdir/$_pkgname"
    mkdir -p "$srcdir/$_pkgname"
    git -C "$startdir" ls-files -z --cached --others --exclude-standard \
        | (cd "$startdir" && while IFS= read -r -d '' _file; do
              [[ -e "$_file" || -L "$_file" ]] && printf '%s\0' "$_file"
          done) \
        | tar -C "$startdir" --null -T - -cf - \
        | tar -C "$srcdir/$_pkgname" -xf -

    cd "$srcdir/$_pkgname"

    mkdir -p \
        "$srcdir/electron-cache" \
        "$srcdir/bun-cache" \
        "$srcdir/bun-install"

    _setup_go_env

    if [[ -d "src/backend" ]]; then
        msg2 "Entering src/backend to download Go modules..."

        pushd "src/backend"
        go mod download -x
        popd
    fi
}

build() {
    cd "$srcdir/$_pkgname"

    export ELECTRON_CACHE="$srcdir/electron-cache"
    export ELECTRON_BUILDER_CACHE="$srcdir/electron-cache"

    export BUN_CACHE="$srcdir/bun-cache"
    export BUN_INSTALL="$srcdir/bun-install"

    _setup_go_env

    bun install
    bun run build
}

package() {
    cd "$srcdir/$_pkgname"

    local _dist_dir="dist/linux-unpacked"

    install -d "$pkgdir/opt/$_pkgname"
    cp -r "$_dist_dir/"* "$pkgdir/opt/$_pkgname/"

    install -d "$pkgdir/usr/bin"
    ln -s \
        "/opt/$_pkgname/$_pkgname" \
        "$pkgdir/usr/bin/$_pkgname"

    install -d "$pkgdir/usr/share/applications"

    cat <<EOF > "$pkgdir/usr/share/applications/$_pkgname.desktop"
[Desktop Entry]
Name=Linux Wallpaper Engine GUI
Comment=Manage wallpapers for linux-wallpaperengine
Exec=/usr/bin/$_pkgname
Icon=$_pkgname
Terminal=false
Type=Application
Categories=Utility;
EOF

    if [[ -f "$_dist_dir/resources/icon.png" ]]; then
        install -Dm644 \
            "$_dist_dir/resources/icon.png" \
            "$pkgdir/usr/share/pixmaps/$_pkgname.png"
    fi
}
