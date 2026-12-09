#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
case "$(uname -s)" in
    Darwin) host=darwin-x86_64; default_sdk="$HOME/Library/Android/sdk" ;;
    Linux) host=linux-x86_64; default_sdk="$HOME/Android/Sdk" ;;
    *) echo "The Android build script supports macOS and Linux." >&2; exit 1 ;;
esac
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-"$default_sdk"}}
ndk=${ANDROID_NDK_HOME:-"$sdk/ndk/28.2.13676358"}
build_tools="$sdk/build-tools/36.0.0"
platform="$sdk/platforms/android-36/android.jar"
java_bin=${JAVA_HOME:+$JAVA_HOME/bin/}
output="$PWD/android/build"
debug_keystore=${ANDROID_DEBUG_KEYSTORE:-"$HOME/.android/debug.keystore"}

compiler="$ndk/toolchains/llvm/prebuilt/$host/bin/aarch64-linux-android26-clang"

for required in "$compiler" "$build_tools/aapt2" "$platform"; do
    if [[ ! -e "$required" ]]; then
        echo "Missing $required. Install Android API 36, Build Tools 36.0.0, and NDK 28.2.13676358." >&2
        exit 1
    fi
done

if ! command -v go >/dev/null 2>&1; then
    echo "Go is missing from PATH. Install the Go version in go.mod and add its bin directory to PATH." >&2
    exit 1
fi

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir -p "$output" "$scratch/lib/arm64-v8a" "$scratch/res/drawable-nodpi" "$scratch/java" "$scratch/dex"
cp ux/images/app-256.png "$scratch/res/drawable-nodpi/gcs.png"

GOOS=android GOARCH=arm64 GOEXPERIMENT=simd CGO_ENABLED=1 CC="$compiler" \
    go build -buildmode=c-shared -trimpath -ldflags="-s -w" -o "$scratch/lib/arm64-v8a/libgcs.so" ./android

"$build_tools/aapt2" compile --dir android/res -o "$scratch/resources.zip"
"$build_tools/aapt2" compile "$scratch/res/drawable-nodpi/gcs.png" -o "$scratch"
"$build_tools/aapt2" link -I "$platform" --manifest android/AndroidManifest.xml \
    --java "$scratch/java" -o "$scratch/unsigned.apk" \
    "$scratch/resources.zip" "$scratch/drawable-nodpi_gcs.png.flat"
"${java_bin}javac" --release 11 -classpath "$platform" -d "$scratch/java" \
    "$scratch/java/com/trollworks/gcs/R.java" android/src/com/trollworks/gcs/*.java
find "$scratch/java" -name '*.class' -print | sort > "$scratch/dex-input"
"$build_tools/d8" --min-api 26 --lib "$platform" --output "$scratch/dex" "@$scratch/dex-input"
(
    cd "$scratch/dex"
    zip -q "$scratch/unsigned.apk" classes.dex
    cd "$scratch"
    zip -q -0 unsigned.apk lib/arm64-v8a/libgcs.so
)
"$build_tools/zipalign" -P 16 -f 4 "$scratch/unsigned.apk" "$scratch/aligned.apk"
if [[ ! -f "$debug_keystore" ]]; then
    mkdir -p "$(dirname "$debug_keystore")"
    "${java_bin}keytool" -genkeypair -keystore "$debug_keystore" -storepass android -keypass android \
        -alias androiddebugkey -dname "CN=Android Debug,O=Android,C=US" -keyalg RSA -keysize 2048 -validity 10000
fi
"$build_tools/apksigner" sign --ks "$debug_keystore" --ks-key-alias androiddebugkey \
    --ks-pass pass:android --key-pass pass:android --out "$scratch/gcs-debug.apk" "$scratch/aligned.apk"
mv "$scratch/gcs-debug.apk" "$output/gcs-debug.apk"
echo "$output/gcs-debug.apk"
