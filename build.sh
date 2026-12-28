#!/bin/bash
# Builds the programs for Linux and their package, dist/tivilauncher_<version>_amd64.deb,
# on Ubuntu 24.04. build.ps1 does the same for Windows.
#   ./build.sh [--version 1.2.3] [--out dist] [--no-interface]
# Without a version, the programs do not update themselves. --no-interface takes
# frontend/dist as it is, for a machine without Node.
#
# TIVILAUNCHER_TWITCH_CLIENT_ID, TIVILAUNCHER_GOOGLE_CLIENT_ID and
# TIVILAUNCHER_GOOGLE_CLIENT_SECRET, from the environment, are the identifiers to build
# in, see build.ps1. None is ever shown.
set -euo pipefail
cd "$(dirname "$0")"

version='' out=dist interface=yes
while (($#)); do
	case $1 in
	--version) version=${2-} && shift 2 ;;
	--out) out=${2:?--out needs a folder} && shift 2 ;;
	--no-interface) interface='' && shift ;;
	*) echo "build.sh: unknown option $1" >&2 && exit 2 ;;
	esac
done
fail() {
	echo "build.sh: $1" >&2
	exit 1
}
[[ $version =~ ^([0-9]+\.[0-9]+\.[0-9]+)?$ ]] || fail 'the version must look like 1.2.3'

trim() { sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' <<<"$1"; }
client=$(trim "${TIVILAUNCHER_TWITCH_CLIENT_ID-}")
google=$(trim "${TIVILAUNCHER_GOOGLE_CLIENT_ID-}")
secret=$(trim "${TIVILAUNCHER_GOOGLE_CLIENT_SECRET-}")
[[ $client =~ ^[A-Za-z0-9]{0,64}$ ]] || fail 'TIVILAUNCHER_TWITCH_CLIENT_ID: expected letters and digits only'
[[ -n $google && -n $secret || -z $google && -z $secret ]] || fail 'TIVILAUNCHER_GOOGLE_CLIENT_ID and TIVILAUNCHER_GOOGLE_CLIENT_SECRET go together'
[[ -z $google || $google =~ ^[A-Za-z0-9_-]{1,128}\.apps\.googleusercontent\.com$ ]] || fail 'TIVILAUNCHER_GOOGLE_CLIENT_ID: expected to end with .apps.googleusercontent.com'
[[ -z $secret || $secret =~ ^[A-Za-z0-9_-]{8,128}$ ]] || fail 'TIVILAUNCHER_GOOGLE_CLIENT_SECRET: unexpected characters or length'

flags='-s -w' # no symbols: Debian packages have none
[[ -z $version ]] || flags+=" -X tivilauncher/internal/update.Version=$version"
identified=$flags
[[ -z $client ]] || identified+=" -X tivilauncher/internal/twitch.BuiltInClientID=$client"
[[ -z $google ]] || identified+=" -X tivilauncher/internal/youtube.BuiltInClientID=$google -X tivilauncher/internal/youtube.BuiltInClientSecret=$secret"

if [[ $interface ]]; then
	npm --prefix frontend install --no-audit --no-fund
	npm --prefix frontend run build
fi
[[ -f frontend/dist/index.html ]] || fail 'frontend/dist is missing: build the interface first'

mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tree=$work/tree
lib=$tree/usr/lib/tivilauncher
share=$tree/usr/share
doc=$share/doc/tivilauncher
mkdir -p "$lib" "$doc/licences" "$tree/DEBIAN" "$work/debian"

tags='production gtk3' # Wails cannot place a window with GTK 4
# build program cgo flags
build() {
	CGO_ENABLED=$2 GOOS=linux GOARCH=amd64 go build -trimpath -buildmode=pie -tags "$tags" -ldflags "$3" -o "$lib/$1" "./cmd/$1"
}
# Those with a page of WebKit need C.
pages=(tivilauncher tivilauncher-browser tivilauncher-config tivilauncher-twitch tivilauncher-video)
others=(tivilauncher-bridge tivilauncher-shell tivilauncher-update)
for name in "${pages[@]}"; do build "$name" 1 "$identified"; done
for name in "${others[@]}"; do build "$name" 0 "$flags"; done
go run ./cmd/tivilauncher-release cookies "$lib"

from=packaging/linux
put() { install -D -m "$1" "$2" "$tree/$3"; }
put 755 $from/tivilauncher-session usr/lib/tivilauncher/tivilauncher-session
put 644 $from/tivilauncher.desktop usr/share/xsessions/tivilauncher.desktop
put 644 $from/tivilauncher-config.desktop usr/share/applications/tivilauncher-config.desktop
put 644 $from/openbox/rc.xml usr/share/tivilauncher/openbox/rc.xml
put 644 $from/picom.conf usr/share/tivilauncher/picom.conf
put 644 $from/org.tivilauncher.policy usr/share/polkit-1/actions/org.tivilauncher.policy
put 644 $from/tivilauncher-recover.service usr/lib/systemd/system/tivilauncher-recover.service
for rules in "$from"/udev/*.rules; do put 644 "$rules" "usr/lib/udev/rules.d/${rules##*/}"; done
for size in 16 24 32 48 256 512; do
	put 644 "brand/icone/icone-$size.png" "usr/share/icons/hicolor/${size}x$size/apps/tivilauncher.png"
done
put 644 brand/icone/icone.svg usr/share/icons/hicolor/scalable/apps/tivilauncher.svg
# Always on: it does nothing without an interrupted update.
mkdir -p "$tree/usr/lib/systemd/system/multi-user.target.wants" "$tree/usr/bin"
ln -s ../tivilauncher-recover.service "$tree/usr/lib/systemd/system/multi-user.target.wants/"
for name in tivilauncher-bridge tivilauncher-config tivilauncher-shell; do
	ln -s "../lib/tivilauncher/$name" "$tree/usr/bin/$name"
done

# The licences of what is built in.
put 644 $from/deb/copyright usr/share/doc/tivilauncher/copyright
licence() { # name folder
	local file
	for file in "$2"/{LICENSE,LICENCE,COPYING,LICENSE.md,LICENSE.txt,NOTICE}; do
		[[ ! -f $file ]] || install -m 644 "$file" "$doc/licences/${1//\//_}-$(basename "$file" .md)"
	done
}
licence go "$(go env GOROOT)"
CGO_ENABLED=1 go list -deps -tags "$tags" -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' \
	"${pages[@]/#/./cmd/}" "${others[@]/#/./cmd/}" | sort -u | while read -r name folder; do licence "$name" "$folder"; done
for name in svelte uqr simple-icons @wailsio/runtime @fontsource-variable/schibsted-grotesk; do
	licence "$name" "frontend/node_modules/$name"
done
package=${version:-0.0.0~dev}
printf 'tivilauncher (%s) noble; urgency=medium\n\n  * See https://github.com/mehdy76/tivilauncher/releases\n\n -- TiviLauncher <noreply@github.com>  %s\n' \
	"$package" "$(date -R -d "@${SOURCE_DATE_EPOCH:-$(date +%s)}")" | gzip -9n >"$doc/changelog.gz"

# The libraries, by the packages that have them here: Ubuntu 24.04.
printf 'Source: tivilauncher\n\nPackage: tivilauncher\nArchitecture: amd64\n' >"$work/debian/control"
libraries=$(cd "$work" && dpkg-shlibdeps -O "${pages[@]/#/$lib/}" "${others[@]/#/$lib/}")
libraries=${libraries#shlibs:Depends=}
[[ $libraries == *libwebkit* ]] || fail 'the libraries of the programs were not found'
sed -e "s/@VERSION@/$package/" -e "s/@SIZE@/$(du -sk --exclude=DEBIAN "$tree" | cut -f1)/" -e "s/@SHLIBS@/$libraries/" \
	$from/deb/control >"$tree/DEBIAN/control"
for script in postinst prerm postrm; do install -m 755 "$from/deb/$script" "$tree/DEBIAN/$script"; done
(cd "$tree" && find usr -type f -print0 | sort -z | xargs -0 md5sum) >"$tree/DEBIAN/md5sums"
# Whatever the umask and the file system.
find "$tree" -type d -exec chmod 755 {} +
find "$tree" -type f ! -perm /111 -exec chmod 644 {} +
dpkg-deb --root-owner-group --build "$tree" "$out/tivilauncher_${package}_amd64.deb"
