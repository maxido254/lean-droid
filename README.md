# LeanDroid

Play Android games on a Windows PC. Double-click `LeanDroid.exe` and a window opens:
emulator controls, Play Store actions, and a file browser for the guest. Google's
official Android Emulator does the heavy lifting.

Google's emulator sends the game's OpenGL ES and Vulkan calls to your GPU
(gfxstream), Windows Hypervisor Platform runs the guest at near-native speed, and
the emulator's ARM-to-x86 translation runs games that only ship ARM libraries.
LeanDroid adds the window, presets, health check, setup, APK installs, Play Store
shortcuts, and the inspector.

`LeanDroid.exe` is a Windows app. Double-click it. No console, no PowerShell, no command line.

## Window

- **Doctor / Setup / Run / Stop / Wipe / Install APK.** The preset box is Auto, Lean, Balanced, or Gaming.
- **Play Store.** Open Play Store, open its Android app settings, or clear Play Store data so you can sign in again.
- **Files.** Lists a folder on the emulator (default `/sdcard`). Double-click a folder, Up, Refresh, Pull a file to the PC, Push a file into the current folder.

Sign in to the Play Store inside the emulator window after the first Run, then install games.

## Quick start

1. Download `LeanDroid-win64.zip` from [Releases](https://github.com/maxido254/lean-droid/releases)
   (or from the latest successful **Build** run in Actions) and unzip it.
2. Turn on virtualization in BIOS (SVM / VT-x) and enable **Windows Hypervisor Platform**
   in Windows Features.
3. Double-click `LeanDroid.exe`. A window opens. Click **Doctor**, then **Setup**, then **Run**.
4. Sign in to the Play Store in the Android window. Use **Open Play Store** if you need it in front.

The Android screen is Google's emulator window, started by this app with no console. Files, Play Store, install, and wipe are buttons in LeanDroid.

## What the inspector reports

Engine (Unity, Unreal, Godot, Cocos, libGDX, …), CPU architectures, graphics and
audio APIs (Vulkan, OpenGL ES, AAudio, …), and dependencies such as Play Services
or Play Integrity. It also says what a translation layer would need for that game.

`inspect` is inside the app log after you install a game. There is no separate console tool.

## Build

GitHub Actions runs the tests, then cross-compiles `LeanDroid.exe` on Windows and
uploads `LeanDroid-win64.zip`. Tagging `v1.0.0` (and pushing the tag) also publishes
that zip as a Release.

Locally, with [Go](https://go.dev/dl/) 1.23 or newer:

```
go test ./...
go build -trimpath -ldflags "-s -w -H windowsgui -X github.com/maxido254/lean-droid/internal/app.Version=1.0.0" -o LeanDroid.exe ./cmd/leandroid
```

There are no third-party modules. The Windows build is a single static exe.

## Limits

- Games that block emulators (anti-cheat, Play Integrity, many competitive shooters)
  will not run, and some can ban accounts. Check a game's rules first.
- Heavy 3D games depend on your GPU and driver. Integrated graphics will struggle.
- There is no keyboard or gamepad mapping yet. Input is mouse-as-touch.
- The exe is unsigned, so SmartScreen may warn the first time you run it. That is
  the normal prompt for a new unsigned program, not a script bundled inside an exe.
