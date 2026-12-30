#!/bin/bash
# Builds our package of UxPlay, in the UCRT64 shell of MSYS2, from its source with our
# patch. The current directory gets release/, with the zip that the TVs download, and the
# source of all that is in it, as its licences (GPL, LGPL) ask.
set -euo pipefail

version=$1 # like 1.74-1
commit=026f9ba0a59d41002958e32f594c50d4be12c687
here=$(cd "$(dirname "$0")" && pwd)
name=uxplay-$version
plugins="app audioconvert audioparsers audioresample autodetect coreelements d3d11 level libav playback typefindfunctions videoconvertscale videoparsersbad volume wasapi2"

rm -rf work release
mkdir -p work/pack/bin work/pack/lib/gstreamer-1.0 work/pack/licenses work/sources release

curl -fsSL --retry 3 -o work/sources/uxplay.tar.gz "https://github.com/FDH2/UxPlay/archive/$commit.tar.gz"
cp "$here/bind-interface.patch" "$here/build.sh" work/sources/
tar -xzf work/sources/uxplay.tar.gz -C work
source=work/UxPlay-$commit
patch -d "$source" -p1 <"$here/bind-interface.patch"
# Without what only the processor of this machine has.
cmake -S "$source" -B work/build -G Ninja -DCMAKE_BUILD_TYPE=Release -DNO_MARCH_NATIVE=ON
cmake --build work/build
strip -o work/pack/bin/uxplay.exe work/build/uxplay.exe
cp "$source/LICENSE" work/pack/licenses/uxplay.txt

for plugin in $plugins; do
  cp "$MINGW_PREFIX/lib/gstreamer-1.0/libgst$plugin.dll" work/pack/lib/gstreamer-1.0/
done
# The libraries that these need, then those that they need themselves.
while :; do
  added=
  for library in $(objdump -p work/pack/bin/* work/pack/lib/gstreamer-1.0/* | sed -n 's/.*DLL Name: //p' | sort -u); do
    if [[ -f $MINGW_PREFIX/bin/$library && ! -f work/pack/bin/$library ]]; then
      cp "$MINGW_PREFIX/bin/$library" work/pack/bin/
      added=yes
    fi
  done
  [[ $added ]] || break
done

# Where each file comes from, with its licence and its source.
{
  for file in work/pack/bin/*.dll; do echo "$MINGW_PREFIX/bin/$(basename "$file")"; done
  for file in work/pack/lib/gstreamer-1.0/*; do echo "$MINGW_PREFIX/lib/gstreamer-1.0/$(basename "$file")"; done
} | xargs pacman -Qqo | sort -u >work/packages
while read -r package; do
  description=$(cat /var/lib/pacman/local/"$package"-[0-9]*/desc)
  field() { sed -n "/^%$1%\$/,/^\$/p" <<<"$description" | sed '1d;/^$/d' | paste -sd' '; }
  echo "$(field BASE) $(field VERSION) ($(field LICENSE))"
  licence=$MINGW_PREFIX/share/licenses/${package#"$MINGW_PACKAGE_PREFIX"-}
  if [[ -d $licence ]]; then cp -r "$licence" work/pack/licenses/; fi
done <work/packages | sort -u >work/pack/licenses/packages.txt
while read -r base version _; do
  curl -fsSL --retry 3 -o "work/sources/$base.src.tar.zst" "https://repo.msys2.org/mingw/sources/$base-${version/:/\~}.src.tar.zst"
done <work/pack/licenses/packages.txt
cat >work/pack/README.txt <<END
UxPlay $version for TiviLauncher, under the GPL version 3: see licenses.
The source of these programs is $name-source.tar, next to where this was downloaded:
https://github.com/mehdy76/tivilauncher/releases/tag/$name
END

(cd work/pack && zip -q -9 -r -X "../../release/$name-windows-x64.zip" .)
tar -cf "release/$name-source.tar" -C work/sources .

# It must start with nothing else: the libraries of MSYS2 are out of reach.
env -i SYSTEMROOT="$SYSTEMROOT" TEMP="$TEMP" PATH=/c/Windows/System32 GST_REGISTRY="$PWD/work/registry" work/pack/bin/uxplay.exe -h >work/help
grep -q UxPlay work/help
(cd release && sha256sum * && stat -c '%s %n' *)
