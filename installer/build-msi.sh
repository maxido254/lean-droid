#!/bin/sh
# Builds LeanDroid.msi from LeanDroid.exe in the current directory.
# Usage: installer/build-msi.sh 2.1.0     (needs: wixl, from the msitools/wixl packages)
set -eu
VER="${1:?usage: build-msi.sh MAJOR.MINOR.BUILD}"
wixl -a x64 -D Version="$VER" -o LeanDroid.msi "$(dirname "$0")/leandroid.wxs"
