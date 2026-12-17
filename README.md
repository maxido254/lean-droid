# LeanDroid

Play Android games on a Windows PC from a clean, lightweight app: a game library, a
Google Play game shelf, one-click start, and drag-and-drop APK installs. One native
`LeanDroid.exe`: no PowerShell, Python or other runtime needed.

**What does the heavy lifting:** Google's official Android Emulator provides the GPU
passthrough (gfxstream / Vulkan), Windows Hypervisor Platform acceleration, and ARM-to-x86
translation for ARM-only games. **What LeanDroid adds:** a friendly GUI, presets sized to
your PC, a health check, one-step setup, APK/XAPK installs, game-friendly tweaks and a game
inspector.

## Quick start

1. Download `LeanDroid.msi` from **Releases** and run it (installs to Program Files with Start Menu and Desktop shortcuts; uninstall from Windows Settings > Apps). A portable `LeanDroid.exe` is published next to it if you prefer no installer.
2. Turn on virtualization in BIOS (SVM / VT-x) and enable **Windows Hypervisor Platform**
   in Windows Features (then restart).
3. In the app: **Start setup** (one-time, about 2-3 GB), then **Start Android**.
4. Open **Game Store**, press **Get on Play** on a game (or search Google Play), sign in to
   Google inside Android once, and install. Your games then appear under **My Games**.

The app opens in its own window (Microsoft Edge in app mode, or Chrome; both are standard on
Windows 10/11) and talks to LeanDroid over a private, token-protected local connection.
Closing the window quits LeanDroid; Android keeps running until you press **Stop**.

## What's in the app

| | |
|---|---|
| **My Games** | Everything you installed, with Play, Info (what the game needs) and Uninstall |
| **Game Store** | A shelf of popular games plus a search box. LeanDroid hosts nothing: "Get" opens the game in the real Google Play Store inside Android |
| **Install APK** | Button or drag-and-drop for `.apk`, `.xapk`, `.apks`, `.apkm` (split APKs and OBB files are handled) |
| **System** | Health check, repair, factory reset |
| **Performance** | Auto, Lean 720p, Balanced 900p, Gaming 1080p |

## Command line

Everything is also available without the GUI:

```
LeanDroid.exe doctor
LeanDroid.exe setup
LeanDroid.exe run --preset gaming        # auto | lean | balanced | gaming
LeanDroid.exe install game.xapk
LeanDroid.exe inspect game.apk --json    # or: inspect --package com.studio.game
LeanDroid.exe stop
LeanDroid.exe wipe
LeanDroid.exe menu                       # simple text menu
```

The old `-Action Run -Preset Gaming` style still works.

## Where things live

Everything is under `%LOCALAPPDATA%\LeanDroid` (Java, Android SDK, the virtual device,
`emulator.log`). Uninstalling the MSI removes the program but keeps this data folder (your games and Android install, several GB); delete `%LOCALAPPDATA%\LeanDroid` yourself to remove it.

## Build from source

Needs Go 1.22+ and nothing else (standard library only).

```bash
go test ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=1.0.0" -o LeanDroid.exe .
```

Push to GitHub and the included workflow tests on Linux and Windows and builds
`LeanDroid.msi` and `LeanDroid.exe`; tag `v2.1.0` to publish it as a Release.

## Limits

- Games that block emulators (anti-cheat, Play Integrity, many competitive shooters) may not
  run or can get accounts banned. Check a game's rules before using any emulator.
- Heavy 3D games depend on your GPU and driver; integrated graphics will struggle.
- There is no keyboard/gamepad mapping yet: input is mouse-as-touch, using the emulator's
  own window and controls.
- Needs an x86-64 Windows PC with hardware virtualization. Windows-on-ARM is not supported.
- The exe is unsigned, so SmartScreen or antivirus may warn about it the first time.
- The emulator runs in its own window; LeanDroid is the launcher around it.
