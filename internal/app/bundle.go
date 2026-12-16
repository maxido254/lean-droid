package app

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// IsBundle reports whether file is a multi-APK bundle (xapk/apks/apkm).
func IsBundle(file string) bool {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".xapk", ".apks", ".apkm":
		return true
	}
	return false
}

// OBB is an expansion file to copy onto the device.
type OBB struct {
	Local  string
	Remote string // absolute path on the device
}

// Bundle is the content of an unpacked xapk/apks/apkm.
type Bundle struct {
	APKs []string
	OBBs []OBB
}

// ExtractBundle unpacks the APKs (and OBB expansion files) of a bundle into
// dest. Local file names are generated, never taken from the archive, so
// hostile entry names cannot write outside dest.
func ExtractBundle(src, dest string) (*Bundle, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", filepath.Base(src), err)
	}
	defer zr.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	b := &Bundle{}
	for i, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, `\`, "/")
		lower := strings.ToLower(name)
		switch {
		case strings.HasSuffix(lower, ".apk") && !strings.HasPrefix(lower, "standalones/"):
			local := filepath.Join(dest, fmt.Sprintf("part%02d.apk", i))
			if err := copyEntry(f, local); err != nil {
				return nil, err
			}
			b.APKs = append(b.APKs, local)
		case strings.HasSuffix(lower, ".obb"):
			remote, ok := obbRemotePath(name)
			if !ok {
				continue
			}
			local := filepath.Join(dest, fmt.Sprintf("part%02d.obb", i))
			if err := copyEntry(f, local); err != nil {
				return nil, err
			}
			b.OBBs = append(b.OBBs, OBB{local, remote})
		}
	}
	if len(b.APKs) == 0 {
		return nil, errors.New("no .apk files found inside the bundle")
	}
	return b, nil
}

// obbRemotePath maps "Android/obb/<pkg>/<file>.obb" inside a bundle to the
// device path, refusing anything with ".." segments.
func obbRemotePath(name string) (string, bool) {
	idx := strings.Index(strings.ToLower(name), "android/obb/")
	if idx < 0 {
		return "", false
	}
	rest := name[idx+len("android/obb/"):]
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return "", false
	}
	for _, p := range parts {
		if p == "" || p == ".." || p == "." {
			return "", false
		}
	}
	return path.Join("/sdcard/Android/obb", rest), true
}

func copyEntry(f *zip.File, local string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(local)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
