# Along — Flutter Mobile App (Android & iOS)

Connected directly to:

```text
https://nonhierarchical-nicky-verminous.ngrok-free.dev
```

*(Configured in `lib/core/config/app_config.dart`, overridable at build time with `--dart-define=API_URL=https://your-domain.com`.)*

## 1. Initialize Platform Folders (one time)

Since this repo contains the clean Dart source (`lib/` + `pubspec.yaml`), generate the native `android/` and `ios/` folders once with Flutter installed:

```bash
cd travel-app
flutter create --platforms=android,ios --org com.along.travel .
flutter pub get
```

Make sure Android has Internet permission in `android/app/src/main/AndroidManifest.xml`:

```xml
<uses-permission android:name="android.permission.INTERNET" />
```

## 2. Build Android APK & Publish on the Download Webpage

```bash
flutter build apk --release
# Copy into the download webpage:
cp build/app/outputs/flutter-apk/app-release.apk ../travel-web/public/downloads/along-android.apk
```

On Windows PowerShell:

```powershell
flutter build apk --release
Copy-Item build\app\outputs\flutter-apk\app-release.apk ..\travel-web\public\downloads\along-android.apk -Force
```

Anyone who opens `travel-web` can tap **Download for Android (.apk)** and install it directly.

## 3. Build for iOS (iPhone)

Apple requires iOS apps to be compiled on macOS/Xcode and distributed via **TestFlight** or the **App Store** (regular iPhones cannot install unsigned `.ipa` files directly from a webpage).

- **With a Mac**:
  ```bash
  flutter build ipa --release
  ```
  Upload `build/ios/ipa/*.ipa` via **Transporter** to App Store Connect → enable **TestFlight** → paste your public TestFlight invite link into `IOS_INSTALL_URL` in `../travel-web/src/App.tsx`.
- **On Windows (no Mac)**: connect this repo to **Codemagic** or **GitHub Actions (`macos-latest`)** to build and upload the iOS IPA to TestFlight automatically.

## 4. Override API URL Later

When you switch from ngrok to your permanent domain (Cloudflare Tunnel or Caddy):

```bash
flutter build apk --release --dart-define=API_URL=https://api.yourdomain.com
flutter build ipa --release --dart-define=API_URL=https://api.yourdomain.com
```

