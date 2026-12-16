# LeanDroid

Play Android games on a Windows PC. LeanDroid is one native program that sets up
Google's official Android Emulator, sizes it to your PC, and tells you what a game
needs before you try it.

Google's emulator does the heavy lifting: gfxstream sends the game's OpenGL ES and
Vulkan calls to your GPU, Windows Hypervisor Platform runs the guest at near-native
speed, and the emulator's ARM-to-x86 translation runs games that only ship ARM
libraries. LeanDroid adds the presets, the health check, setup, APK installs, a few
game-friendly tweaks, and the inspector.

`LeanDroid.exe` is a real compiled program. It does not wrap a PowerShell script,
and it does not need Python. `apkinspect.exe` in the download is the same program
under another name.

## Quick start

1. Download `LeanDroid-win64.zip` from [Releases](https://github.com/maxido254/lean-droid/releases)
   (or from the latest successful **Build** run in Actions) and unzip it.
2. Turn on virtualization in BIOS (SVM / VT-x) and enable **Windows Hypervisor Platform**
   in Windows Features.
3. Run `LeanDroid.exe` and pick **Doctor**, then **Setup**, then **Run - Auto**.
4. Sign in to the Play Store inside the emulator and install games.

Double-clicking the exe opens the menu. From a terminal:

```
LeanDroid.exe doctor
LeanDroid.exe setup
LeanDroid.exe run --preset auto        # Lean | Balanced | Gaming | Auto
LeanDroid.exe install game.apk
LeanDroid.exe inspect --package com.studio.game
LeanDroid.exe inspect game.apk --json
LeanDroid.exe stop
LeanDroid.exe wipe
```

The old flags still work: `-Action Run -Preset Gaming`, `-ApkPath`, `-Package`.

Dropping an `.apk` onto `LeanDroid.exe` installs it. `apkinspect.exe game.apk`
prints the same report as `LeanDroid.exe inspect`.

## What the inspector reports

Engine (Unity, Unreal, Godot, Cocos, libGDX, …), CPU architectures, graphics and
audio APIs (Vulkan, OpenGL ES, AAudio, …), and dependencies such as Play Services
or Play Integrity. It also says what a translation layer would need for that game.

`inspect --package` pulls the APKs from the running emulator. You can also pass
APK files directly, including split APKs.

## Build

GitHub Actions runs the tests, then cross-compiles `LeanDroid.exe` on Windows and
uploads `LeanDroid-win64.zip`. Tagging `v1.0.0` (and pushing the tag) also publishes
that zip as a Release.

Locally, with [Go](https://go.dev/dl/) 1.23 or newer:

```
go test ./...
go build -trimpath -ldflags "-s -w -X github.com/maxido254/lean-droid/internal/app.Version=1.0.0" -o LeanDroid.exe ./cmd/leandroid
```

There are no third-party modules. The Windows build is a single static exe.

## Limits

- Games that block emulators (anti-cheat, Play Integrity, many competitive shooters)
  will not run, and some can ban accounts. Check a game's rules first.
- Heavy 3D games depend on your GPU and driver. Integrated graphics will struggle.
- There is no keyboard or gamepad mapping yet. Input is mouse-as-touch.
- The exe is unsigned, so SmartScreen may warn the first time you run it. That is
  the normal prompt for a new unsigned program, not a script bundled inside an exe.
