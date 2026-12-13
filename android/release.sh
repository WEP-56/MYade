#!/usr/bin/env bash
# Optional Linux CI path for an unsigned release without the Gradle plugin portal.
# Everything except the SDK, Java and usual shell tools is pinned in jars.lock.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ANDROID_HOME:?Set ANDROID_HOME to an SDK containing platform 35 and build-tools 35.0.0}"
bt="$ANDROID_HOME/build-tools/35.0.0"
sdk="$ANDROID_HOME/platforms/android-35/android.jar"
src="$PWD/android/app/src/main"
target="$PWD/android/build"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
mkdir -p "$out"/{compiler,dex,res/drawable-nodpi,assets} "$target"
while read -r digest file url; do
  curl -fsSL --retry 2 "$url" -o "$out/$file"
  printf '%s  %s\n' "$digest" "$out/$file" | sha256sum --check --status
done < android/jars.lock

stdlib="$out/compiler/kotlin-stdlib-2.1.20.jar"
kotlinc() {
  java -Xmx768m -cp "$out/compiler/*" org.jetbrains.kotlin.cli.jvm.K2JVMCompiler \
    -no-stdlib -no-reflect -jvm-target 17 "$@"
}
cp="$stdlib:$out/core.jar:$out/json.jar:$out/junit.jar:$out/hamcrest.jar"
kotlinc -cp "$cp" -d "$out/test.jar" "$src/java/dev/myade/app/Protocol.kt" android/app/src/test/java
java -cp "$out/test.jar:$cp" org.junit.runner.JUnitCore dev.myade.app.ProtocolTest

cp -r "$src/res/." "$out/res/"
cp -r "$src/assets/." "$out/assets/"
cp resources/icon.png "$out/res/drawable-nodpi/"
cp internal/app/camp/{dawn,dusk}.png "$out/assets/"
sed 's/<manifest /<manifest package="dev.myade.app" /' "$src/AndroidManifest.xml" > "$out/AndroidManifest.xml"
read -r app version code sdkmin < <(python3 - <<'PY'
import json
m = json.load(open('mygo.json'))
v = m['version']
x, y, z = map(int, v.split('-')[0].split('.'))
assert 0 <= y < 1000 and 0 <= z < 1000
print(m['identifier'], v, x * 1000000 + y * 1000 + z, m['android']['minSdk'])
PY
)
"$bt/aapt2" compile --dir "$out/res" -o "$out/compiled.zip"
"$bt/aapt2" link -o "$out/base.apk" --manifest "$out/AndroidManifest.xml" \
  --min-sdk-version "$sdkmin" --target-sdk-version 35 --version-code "$code" --version-name "$version" \
  --rename-manifest-package "$app" -I "$sdk" -A "$out/assets" "$out/compiled.zip"
kotlinc -cp "$sdk:$stdlib:$out/core.jar" -d "$out/app.jar" "$src/java"
java -Xmx768m -cp "$out/r8.jar" com.android.tools.r8.D8 --release --min-api "$sdkmin" \
  --lib "$sdk" --output "$out/dex" "$out/app.jar" "$stdlib" "$out/core.jar" "$out/compiler/annotations-13.0.jar"
(cd "$out/dex" && zip -q ../base.apk classes*.dex)
apk="$target/MYade-$version-unsigned.apk"
"$bt/zipalign" -f 4 "$out/base.apk" "$apk"
"$bt/zipalign" -c 4 "$apk"
"$bt/aapt" dump badging "$apk" | grep -E '^package:|^sdkVersion:|^targetSdkVersion:|^launchable-activity:'
echo "$apk"
