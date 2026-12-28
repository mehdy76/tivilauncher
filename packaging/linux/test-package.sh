#!/bin/bash
# Tests the package, its session and its updates, as root in a container of the image of
# Dockerfile: it removes and installs packages, and adds an account.
#   packaging/linux/test-package.sh <copy of the project, with frontend/dist>
# The updates are signed with a key made for the test, which only the packages built here
# accept. What the image lacks has a stand-in: pkexec lets everything through, so polkit,
# udev, systemd and the login screens are not tested.
set -euo pipefail
[[ -f /.dockerenv && $EUID = 0 ]] || { echo 'only as root in a container' >&2; exit 2; }
cd "${1:?the copy of the project}"
work=/tmp/tivilauncher-test
rm -rf "$work" && mkdir -p "$work" && chmod 755 "$work"
key=internal/update/release.pub
cp "$key" "$work/release.pub"
display=:77
failed=0
cleanup() {
	cp "$work/release.pub" "$key"
	pkill -u tv || :
	[[ -z ${xvfb-} ]] || kill "$xvfb" || :
}
trap cleanup EXIT

ok() { echo "ok    $1"; }
bad() { echo "FAIL  $1" && failed=1; }
check() { # what command...
	local what=$1 && shift
	if "$@" >"$work/last" 2>&1; then ok "$what"; else tail -20 "$work/last"; bad "$what"; fi
}
refused() { local what=$1 && shift; if "$@" >"$work/last" 2>&1; then bad "$what"; else ok "$what"; fi; }
within() { # seconds command...
	local end=$((SECONDS + $1)) && shift
	until "$@" >/dev/null 2>&1; do ((SECONDS < end)) || return 1; sleep 0.2; done
}

# --- stand-ins
standin() { # package, its files being in $work/$1
	# dpkg forgets a package without a file of its own.
	mkdir -p "$work/$1/DEBIAN" "$work/$1/usr/share/doc/$1" && touch "$work/$1/usr/share/doc/$1/stand-in"
	printf 'Package: %s\nVersion: 99\nArchitecture: all\nMaintainer: test <test@localhost>\nDescription: stand-in\n' "$1" >"$work/$1/DEBIAN/control"
	dpkg-deb --root-owner-group --build "$work/$1" "$work/$1.deb" >/dev/null
}
missing=()
for name in dbus dbus-user-session libgomp1 libpam-systemd lxpolkit mpv openbox pci.ids picom pkexec polkitd udev x11-utils x11-xserver-utils xserver-xorg; do
	dpkg -s "$name" >/dev/null 2>&1 || missing+=("$name")
done
for name in "${missing[@]}"; do
	mkdir -p "$work/$name/usr/bin"
	case $name in
	pkexec)
		cat >"$work/pkexec.c" <<-'C'
			#include <unistd.h>
			int main(int n, char **a) { char id[20]; sprintf(id, "%d", getuid()); a++; if (*a && (*a)[0] == '-') a++; clearenv(); setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin", 1); setenv("PKEXEC_UID", id, 1); setgid(0); setuid(0); execv(*a, a); return 127; }
		C
		gcc -w -include stdlib.h -include stdio.h -o "$work/pkexec/usr/bin/pkexec" "$work/pkexec.c" && chmod 4755 "$work/pkexec/usr/bin/pkexec" ;;
	x11-xserver-utils)
		printf '#!/bin/sh\necho "$@" >>/tmp/xset.log\n' >"$work/$name/usr/bin/xset" && chmod 755 "$work/$name/usr/bin/xset" ;;
	esac
	standin "$name"
done
echo "stand-ins: ${missing[*]}"
for name in "${missing[@]}"; do dpkg -i "$work/$name.deb" >/dev/null; done
# Of the PC: internal/secret needs it.
[[ -s /etc/machine-id ]] || dbus-uuidgen >/etc/machine-id
id tv >/dev/null 2>&1 || useradd -m tv

# --- packages of three versions, with a key of the test
: >"$key"
go build -o "$work/release-tool" ./cmd/tivilauncher-release
HOME=$work "$work/release-tool" keygen >/dev/null
TIVILAUNCHER_RELEASE_KEY=$(<"$work/tivilauncher-release.key")
variable=$(sed -n 's/.*keyVariable *= *"\(.*\)"/\1/p' cmd/tivilauncher-release/main.go)
export "$variable=$TIVILAUNCHER_RELEASE_KEY"
go build -o "$work/release-tool" ./cmd/tivilauncher-release
for version in 1.2.0 1.2.1 1.2.2; do
	bash build.sh --version "$version" --no-interface --out "$work/debs" >"$work/build.log" 2>&1 || { tail "$work/build.log"; exit 1; }
done
old=$work/debs/tivilauncher_1.2.0_amd64.deb
check 'lintian without errors' lintian --fail-on error "$old"

# --- install, again, remove, purge
dpkg -P tivilauncher >/dev/null 2>&1 || :
state() { dpkg-query -W -f '${Status} ${Version}' tivilauncher 2>/dev/null; }
check 'install' apt-get install -y --no-install-recommends "$old"
check 'install again' apt-get install -y --reinstall "$old"
check 'the programs start' bash -c 'for p in shell update; do /usr/lib/tivilauncher/tivilauncher-$p check || exit 1; done'
check 'every program finds its libraries' bash -c '! ldd /usr/lib/tivilauncher/tivilauncher* 2>/dev/null | grep "not found"'
check 'desktop entries' bash -c 'cd /usr/share; command -v desktop-file-validate || exit 0; desktop-file-validate applications/tivilauncher-config.desktop'
runuser -u tv -- mkdir -p /home/tv/.config/TiviLauncher
runuser -u tv -- touch /home/tv/.config/TiviLauncher/kept
mkdir -p /var/lib/tivilauncher /var/log/tivilauncher && touch /var/lib/tivilauncher/x
check 'remove' dpkg -r tivilauncher
check 'nothing is left but the state' bash -c '[[ ! -e /usr/lib/tivilauncher && ! -e /usr/share/xsessions/tivilauncher.desktop && -e /var/lib/tivilauncher/x ]]'
check 'purge' dpkg -P tivilauncher
check 'purge takes the state and leaves the settings' bash -c '[[ ! -e /var/lib/tivilauncher && ! -e /var/log/tivilauncher && -e /home/tv/.config/TiviLauncher/kept ]]'

# --- the automatic login
apt-get install -y --no-install-recommends "$old" >/dev/null 2>&1
mkdir -p /etc/X11 /etc/lightdm && echo /usr/sbin/lightdm >/etc/X11/default-display-manager
shell=/usr/lib/tivilauncher/tivilauncher-shell
runtime=$work/runtime && mkdir "$runtime" && chown tv "$runtime" && chmod 700 "$runtime"
tv() { runuser -u tv -- env HOME=/home/tv USER=tv LOGNAME=tv XDG_RUNTIME_DIR="$runtime" DISPLAY="$display" "$@"; }
conf=/etc/lightdm/lightdm.conf.d/90-tivilauncher.conf
check 'automatic login on' tv "$shell" install && cat "$work/last"
check 'LightDM opens the account' grep -qx 'autologin-user=tv' "$conf"
check 'status' tv "$shell" status
check 'automatic login off' tv "$shell" uninstall
check 'nothing is left of it' test ! -e "$conf"
tv "$shell" install >/dev/null 2>&1 || :

# --- the session
Xvfb "$display" -screen 0 1280x720x24 >/dev/null 2>&1 & xvfb=$!
within 10 xdpyinfo -display "$display" || { echo 'no Xvfb' >&2; exit 1; }
launcher=/usr/lib/tivilauncher/tivilauncher
mv "$launcher" "$work/launcher"
cat >"$launcher" <<'L'
#!/bin/sh
# Ends with the codes of /tmp/codes, one after the other.
echo start >>/tmp/starts
read -r code </tmp/codes
rest=$(sed 1d /tmp/codes)
echo "$rest" >/tmp/codes
[ "$code" != stay ] || exec sleep 600
exit "${code:-10}"
L
chmod 755 "$launcher"
session() { # codes...
	printf '%s\n' "$@" >/tmp/codes && : >/tmp/starts && chmod 666 /tmp/codes /tmp/starts
	tv /usr/lib/tivilauncher/tivilauncher-session >"$work/session.log" 2>&1
}
starts() { [[ $(wc -l </tmp/starts) = "$1" ]]; }
alone() { ! pgrep -a -u tv 'openbox|picom|tivilauncher|lxpolkit|dbus'; }
session 10 || :
check '"Desktop" ends the session at once' starts 1
check 'nothing of the session is left' within 5 alone
session 11 11 10 || :
check 'a restart that is asked for starts again' starts 3
session 1 10 || :
check 'a crash starts again' starts 2
session 12 10 || :
check 'a page that hung starts again' starts 2
session 1 1 1 1 1 1 1 1 || :
check 'a launcher that keeps crashing ends the session' starts 3
session stay & running=$!
check 'openbox, picom and the bridge run' within 10 bash -c 'pgrep -u tv openbox && pgrep -u tv picom && pgrep -u tv -f tivilauncher-bridge'
check 'xrender without OpenGL' pgrep -u tv -f 'picom.*--backend xrender'
pkill -u tv -x picom
check 'picom comes back' within 10 pgrep -u tv -x picom
pkill -u tv -f tivilauncher-bridge
check 'the bridge comes back' within 15 pgrep -u tv -f 'tivilauncher-bridge --log-dir'
pkill -TERM -u tv -f '^/bin/sh /usr/lib/tivilauncher/tivilauncher-session'
check 'the session ends when it is told to' within 15 bash -c "! kill -0 $running"
check 'and leaves nothing' within 10 alone
wait "$running" || :

# --- the updates, with the real launcher
mv "$work/launcher" "$launcher"
printf '## Français\n\n- Du neuf.\n\n## English\n\n- News.\n' >"$work/notes.md"
release() { # version
	rm -rf "$work/release-$1"
	"$work/release-tool" pack --version "$1" --bin "" --out "$work/release-$1" --notes "$work/notes.md" \
		--deb "$work/debs/tivilauncher_$1_amd64.deb"
}
check 'sign' release 1.2.1 && release 1.2.2 && release 1.2.0
folder=/home/tv/.local/share/TiviLauncher/update
place() { # version
	rm -rf "$folder" && tv mkdir -p "$folder"
	install -o tv -m 644 "$work/release-$1/tivilauncher-linux.json" "$folder/tivilauncher-linux.json"
	install -o tv -m 644 "$work/release-$1/tivilauncher_$1_amd64.deb" "$folder/tivilauncher.deb"
}
version() { [[ $(state) = "install ok installed $1" ]]; }
updater=/usr/lib/tivilauncher/tivilauncher-update
# The answer that the user gives to root, without a home screen.
direct() { # answer
	python3 - "$folder" "$1" <<-'P'
		import struct, subprocess, sys
		folder, answer = sys.argv[1:]
		p = subprocess.Popen(["/usr/lib/tivilauncher/tivilauncher-update", "install"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
		try:
		    for name in "tivilauncher-linux.json", "tivilauncher.deb":
		        data = open(folder + "/" + name, "rb").read()
		        p.stdin.write(struct.pack(">I", len(data)) + data)
		    p.stdin.flush()
		    if p.stdout.readline().startswith(b"in place"):
		        p.stdin.write(answer.encode() + b"\n")
		    p.stdin.close()
		except BrokenPipeError:
		    pass
		sys.exit(p.wait())
	P
}
place 1.2.1
printf x >>"$folder/tivilauncher.deb"
refused 'a changed package is refused' direct works
place 1.2.1 && sed -i 's/1\.2\.1/1.2.9/' "$folder/tivilauncher-linux.json"
refused 'a changed description is refused' direct works
place 1.2.0
refused 'the same version is refused' direct works
place 1.2.1
refused 'an update that does not work is undone' direct fails
check 'the previous version is back' version 1.2.0
check 'an update that works stays' direct works
check 'the new version is there' version 1.2.1
place 1.2.0
refused 'an older version is refused' direct works
check 'only root writes there' bash -c '[[ $(stat -c "%U %a" /var/lib/tivilauncher/update) = "root 700" ]]'
check 'no update is left to undo' test ! -e /var/lib/tivilauncher/update/previous.deb
# Signed, but not what it says.
cp -r "$work/debs" "$work/other"
other() { # name version
	rm -rf "$work/tree" && dpkg-deb -R "$work/debs/tivilauncher_1.2.2_amd64.deb" "$work/tree"
	sed -i "s/^Package: .*/Package: $1/; s/^Version: .*/Version: $2/" "$work/tree/DEBIAN/control"
	dpkg-deb --root-owner-group --build "$work/tree" "$work/debs/tivilauncher_1.2.2_amd64.deb" >/dev/null
	release 1.2.2 && place 1.2.2
	cp "$work/other/tivilauncher_1.2.2_amd64.deb" "$work/debs/"
}
other bash 1.2.2
refused 'another package is refused' direct works
other tivilauncher 1.0.0
refused 'a package of another version is refused' direct works
check 'nothing has changed' version 1.2.1

# From the account, as the launcher does, in a session with the real launcher.
release 1.2.2 && place 1.2.2
tv /usr/lib/tivilauncher/tivilauncher-session >"$work/session.log" 2>&1 & running=$!
check 'the real launcher shows in the session' within 60 pgrep -u tv -x tivilauncher
sleep 15
import -display "$display" -window root "$work/screen.png" || :
check 'the screen is not black' bash -c "[[ \$(identify -format '%k' $work/screen.png) -gt 50 ]]"
# The settings, over it, from a keyboard.
active() { tv xprop -id "$(tv xdotool getactivewindow)" WM_CLASS | grep -q "$1"; }
tv xdotool key ctrl+alt+s
check 'Ctrl+Alt+S opens the settings above' within 20 active tivilauncher-config
sleep 5
import -display "$display" -window root "$work/settings.png" || :
tv xdotool key ctrl+alt+s
check 'and closes them' within 10 active '"tivilauncher"'
check 'the program of the settings ends' within 10 bash -c '! pgrep -u tv -f tivilauncher-config'
tv "$updater" >"$work/ask.log" 2>&1 & asked=$!
check 'the package is in place' within 60 version 1.2.2
# The launcher leaves by itself after an update that it asked for.
pkill -KILL -u tv -x tivilauncher || :
if wait "$asked"; then ok 'the update from the account'; else bad 'the update from the account' && cat "$work/ask.log"; fi
check 'the new version stays' version 1.2.2
pkill -TERM -u tv -f '^/bin/sh /usr/lib/tivilauncher/tivilauncher-session' || :
wait "$running" || :

check 'purge with the automatic login on' dpkg -P tivilauncher
check 'the automatic login is off again' test ! -e "$conf"
((failed == 0)) && echo 'all good'
exit "$failed"
