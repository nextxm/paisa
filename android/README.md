# Paisa Android (MVP Companion)

Native Android client (Kotlin + Jetpack Compose) for a self-hosted `paisa serve` instance.

## Prerequisites

- **Android Studio** (or **JDK 17** + Android SDK Platform 35)
- A running Paisa server (`paisa serve`) reachable via LAN, Tailscale, or HTTPS

## Building & Testing

From `android/` (or using the root `Makefile` targets):

```bash
# Run unit tests
./gradlew testDebugUnitTest

# Build debug APK
./gradlew assembleDebug

# Generate Kotlin DTOs from ../api/openapi.yaml
./gradlew openApiGenerate
```

## Installing on a Phone

```bash
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

- **Android Emulator:** Connect to `http://10.0.2.2:<port>` to reach `paisa serve` on your host machine.
- **Physical Device:** Connect to your host LAN/Tailscale IP (e.g. `http://192.168.1.x:<port>`).
