# Maintainer: AzPepoze <azpepoze@gmail.com>

pkgname=linux-wallpaperengine-gui-krappau-git
_pkgname=linux-wallpaperengine-gui
pkgver=r1.0000000
pkgrel=1
pkgdesc="Manage animated wallpapers with linux-wallpaperengine, with GPU memory pause"
arch=('x86_64')
url="https://github.com/krappaU/linux-wallpaperengine-gui"
license=('GPL-3.0-only')

depends=(
    'linux-wallpaperengine'
    'qt6-base'
    'qt6-declarative'
    'qt6-svg'
    'qt6-wayland'
    'gtk3'
    'libayatana-appindicator'
    'xorg-xrandr'
)

optdepends=(
    'awww: show a still image of the wallpaper while it is paused (otherwise the engine is frozen)'
    'xorg-xprop: pause the wallpaper when a full-screen app is open'
    'libnotify: desktop notifications'
    'psmisc: clean up stuck wallpaper processes (killall)'
    'zenity: pop-up questions'
    'kdialog: pop-up questions (KDE)'
    'xdg-utils: open the config file in your editor'
)

makedepends=(
    'clang'
    'git'
    'go'
    'lld'
    'pkgconf'
    'xmake'
)

options=('!strip' '!debug')

# Installs to the same paths as the original packages, so only one of them can
# be installed at a time.
provides=("$_pkgname")
conflicts=("$_pkgname" "${_pkgname}-git" "${_pkgname}-bin")

# Built in the local working tree next to this PKGBUILD (uncommitted changes
# included), not from a fresh clone. A copy inside the repo would not work:
# xmake builds the outer project.
source=()
sha256sums=()

pkgver() {
    printf "r%s.%s" \
        "$(git -C "$startdir" rev-list --count HEAD)" \
        "$(git -C "$startdir" rev-parse --short HEAD)"
}

# The build and install steps are shared with the other Arch packages.
build() {
    bash "$startdir/packaging/arch/steps.sh" build "$startdir"
}

package() {
    bash "$startdir/packaging/arch/steps.sh" package "$startdir" "$pkgdir"
}
