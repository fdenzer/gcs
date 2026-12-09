# GCS for Android

The Android app runs the GCS workspace and editors from this checkout. It is built for
64-bit ARM devices running Android 8.0 or later. It reflows as you rotate the
device or resize its window. At widths below 900 dp, Library and Documents use
separate full-width views and the Library has Results and Details tabs. Wider
windows support pinning the Library beside your documents.

## Build and install

Install the Go version from [go.mod](../go.mod), a JDK (17 or later), and Android SDK
Platform 36, Build Tools 36.0.0, Platform Tools, and NDK 28.2.13676358. Set `ANDROID_HOME`
to the SDK directory and `JAVA_HOME` to the JDK directory if its tools are outside
your `PATH`.

Confirm `go version` works in the terminal you use to build. If you unpacked Go
into a custom directory, put that installation's `bin` directory on `PATH`.

From the repository root:

```sh
./android/build.sh
"$ANDROID_HOME/platform-tools/adb" install -r android/build/gcs-debug.apk
```

The script uses the standard Android debug keystore. Set `ANDROID_DEBUG_KEYSTORE`
to use a different debug keystore. The generated APK lives in `android/build/`.

## Use the workspace

- Use **Import file** to open a file from Android storage. GCS edits a working
  copy in its private storage. Use the Android picker again to import another file.
- Use the GCS **File** menu to create or save documents in private storage.
  **Export sheet** writes the active character sheet, including current changes,
  to a location you choose in Android's document picker.
- Tap to click, hold and release for a right-click, drag with one finger, and scroll
  with two fingers. The **Keyboard** button opens the software keyboard for the
  focused GCS field. Hardware keyboards and mice also work.

Android-specific document export currently covers character sheets. The
workspace uses software rendering and desktop-style controls.
