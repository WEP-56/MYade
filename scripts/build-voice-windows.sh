#!/usr/bin/env bash
# Linux -> Windows amd64. Never fetch or package user model weights.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
out="$root/resources/windows-amd64"
version=1.9.6
sha=7ab15dc88022d2425ad94dcffd8abbf1b6d7018089b4e48d6b40780738e0b445
if [[ -n ${WHISPER_ARCHIVE:-} ]]; then
  cp -- "$WHISPER_ARCHIVE" "$tmp/whisper.tar.gz"
else
  curl -fsSL --proto '=https' --proto-redir '=https' --retry 3 \
    "https://codeload.github.com/ggml-org/whisper.cpp/tar.gz/refs/tags/v$version" \
    -o "$tmp/whisper.tar.gz"
fi
echo "$sha  $tmp/whisper.tar.gz" | sha256sum -c -
tar -xzf "$tmp/whisper.tar.gz" -C "$tmp"
src="$tmp/whisper.cpp-$version"
cmp "$src/LICENSE" "$out/voice-licenses/whisper.cpp-LICENSE.txt"
for name in myade-voice myade-voice-avx2; do
  avx=OFF
  if [[ $name == *-avx2 ]]; then avx=ON; fi
  cmake -S "$root/native/voice" -B "$tmp/$name" \
    -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=x86_64 \
    -DCMAKE_C_COMPILER=x86_64-w64-mingw32-gcc-posix \
    -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-g++-posix \
    -DWHISPER_SOURCE="$src" -DCMAKE_BUILD_TYPE=Release -DMYADE_AVX2="$avx"
  cmake --build "$tmp/$name" --target myade-voice --parallel "${VOICE_JOBS:-3}"
  exe="$tmp/$name/myade-voice.exe"
  # Avoid shipping an accidental dependency on a developer's MinGW runtime.
  dlls=$(x86_64-w64-mingw32-objdump -p "$exe" | awk '/DLL Name:/ {print tolower($3)}')
  [[ -n $dlls ]]
  for dll in $dlls; do
    case "$dll" in
      advapi32.dll|kernel32.dll|msvcrt.dll|user32.dll|bcrypt.dll) ;;
      *) echo "unexpected voice runtime dependency: $dll" >&2; exit 1 ;;
    esac
  done
done
for name in myade-voice myade-voice-avx2; do
  install -m 0755 "$tmp/$name/myade-voice.exe" "$out/$name.exe"
done
