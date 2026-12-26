#!/bin/sh
# release.sh builds the release archives into dist/release/:
#
#   scripts/release.sh cli        VERSION   CLI for every OS/arch + Windows desktop app
#   scripts/release.sh gui-linux  VERSION   Linux desktop app, this machine's arch (cgo)
#   scripts/release.sh gui-macos  VERSION   macOS desktop app, arm64 and amd64 (on a Mac)
#   scripts/release.sh checksums            SHA256SUMS of every archive
#
# Each archive holds one folder <name>/ with the binary, LICENSE and
# README.md: .tar.gz for Linux and macOS, .zip for Windows. Names are
# tapo-go-<version>-<os>-<arch> and tapo-viewer-<version>-<os>-<arch>.
set -eu

out=dist/release
work=$out/work

ldflags() { # $1: version, $2: extra flags
	echo "-s -w ${2:-}-X main.buildVersion=$1"
}

# build NAME BINARY PACKAGE OS ARCH CGO VERSION EXTRA_LDFLAGS TAGS
build() {
	name=$1 bin=$2 pkg=$3 os=$4 arch=$5 cgo=$6 version=$7 extra=$8 tags=$9
	dir=$work/$name
	mkdir -p "$dir"
	echo "build $name"
	CGO_ENABLED=$cgo GOOS=$os GOARCH=$arch go build -trimpath -tags "$tags" \
		-ldflags "$(ldflags "$version" "$extra")" -o "$dir/$bin" "$pkg"
	cp LICENSE README.md "$dir/"
	if [ "$os" = windows ]; then
		(cd "$work" && zip -qr -FS "../$name.zip" "$name") # -FS: the archive matches the folder
	else
		tar -C "$work" -czf "$out/$name.tar.gz" "$name"
	fi
}

need_version() {
	if [ -z "${1:-}" ]; then
		echo "usage: $0 $2 VERSION" >&2
		exit 2
	fi
}

mkdir -p "$out" "$work"
case "${1:-}" in
cli)
	need_version "${2:-}" cli
	v=$2
	for t in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
		os=${t%/*} arch=${t#*/} ext=""
		[ "$os" = windows ] && ext=.exe
		build "tapo-go-$v-$os-$arch" "tapo-go$ext" ./cmd/tapo-go "$os" "$arch" 0 "$v" "" ""
	done
	for arch in amd64 arm64; do # the desktop app builds for Windows without cgo
		build "tapo-viewer-$v-windows-$arch" tapo-viewer.exe ./cmd/tapo-viewer windows "$arch" 0 "$v" "-H windowsgui " novulkan
	done
	;;
gui-linux)
	need_version "${2:-}" gui-linux
	arch=$(go env GOARCH)
	build "tapo-viewer-$2-linux-$arch" tapo-viewer ./cmd/tapo-viewer linux "$arch" 1 "$2" "" novulkan
	;;
gui-macos)
	need_version "${2:-}" gui-macos
	for arch in arm64 amd64; do # clang builds both on Apple silicon
		build "tapo-viewer-$2-darwin-$arch" tapo-viewer ./cmd/tapo-viewer darwin "$arch" 1 "$2" "" ""
	done
	;;
checksums)
	(cd "$out" && ls *.tar.gz *.zip >/dev/null && sha256sum *.tar.gz *.zip >SHA256SUMS && cat SHA256SUMS)
	;;
*)
	sed -n '2,10p' "$0" >&2
	exit 2
	;;
esac
