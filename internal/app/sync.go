package app

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"leandroid/internal/env"
	"leandroid/internal/host"
	"leandroid/internal/ui"
)

// SyncFolders are the Android folders that are mirrored into the Desktop
// folder. Android's own app data is deliberately not included.
var SyncFolders = []string{"Pictures", "DCIM", "Download", "Movies", "Music", "Documents"}

const (
	androidStorage = "/sdcard"
	syncEvery      = 20 * time.Second
	partSuffix     = ".leandroid-part"
)

// SyncDir is the Desktop folder that mirrors Android's shared storage:
// Desktop\LeanDroid, or $LEANDROID_SYNC if set.
func SyncDir() string {
	if d := os.Getenv("LEANDROID_SYNC"); d != "" {
		return d
	}
	return filepath.Join(host.DesktopDir(), "LeanDroid")
}

type fileInfo struct{ Size, MTime int64 }

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// hidden reports whether any part of rel starts with a dot. Android keeps
// trash, pending downloads and thumbnails in such names; they are not synced.
func hidden(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") && part != "." {
			return true
		}
	}
	return false
}

// parseRemote parses lines of "size mtime ./relative/path" printed by
// `find . -type f -exec stat -c '%s %Y %n' {} +`.
func parseRemote(out string) map[string]fileInfo {
	files := map[string]fileInfo{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(f) != 3 {
			continue
		}
		size, err1 := strconv.ParseInt(f[0], 10, 64)
		mtime, err2 := strconv.ParseInt(f[1], 10, 64)
		rel := strings.TrimPrefix(f[2], "./")
		if err1 != nil || err2 != nil || rel == "" || hidden(rel) {
			continue
		}
		files[rel] = fileInfo{size, mtime}
	}
	return files
}

func listLocal(root string) map[string]fileInfo {
	files := map[string]fileInfo{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if hidden(rel) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			files[rel] = fileInfo{info.Size(), info.ModTime().Unix()}
		}
		return nil
	})
	return files
}

type syncPlan struct{ pull, push []string }

// planSync decides what to copy. A file that exists on one side only is
// copied across. When both sides have it and the sizes differ, the newer one
// wins. Nothing is ever deleted, so a mistake can never lose a file.
func planSync(local, remote map[string]fileInfo) syncPlan {
	var p syncPlan
	for rel, r := range remote {
		if l, ok := local[rel]; !ok || (l.Size != r.Size && r.MTime > l.MTime) {
			p.pull = append(p.pull, rel)
		}
	}
	for rel, l := range local {
		if r, ok := remote[rel]; !ok || (l.Size != r.Size && l.MTime >= r.MTime) {
			p.push = append(p.push, rel)
		}
	}
	sort.Strings(p.pull)
	sort.Strings(p.push)
	return p
}

// SyncResult counts the files copied by one sync.
type SyncResult struct{ Pulled, Pushed int }

var syncMu sync.Mutex

// Sync copies new and changed files both ways between Android and the Desktop
// folder. Deleting a file on one side does not delete it on the other.
func (a *App) Sync(ctx context.Context) (SyncResult, error) {
	if _, err := a.needRunning(ctx); err != nil {
		return SyncResult{}, err
	}
	return syncWith(ctx, a.adb(), SyncDir())
}

func syncWith(ctx context.Context, adb env.Adb, root string) (SyncResult, error) {
	var res SyncResult
	if !syncMu.TryLock() {
		return res, nil // a sync is already running
	}
	defer syncMu.Unlock()
	for _, name := range SyncFolders {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			return res, err
		}
	}
	var first error
	for _, name := range SyncFolders {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		pulled, pushed, err := syncFolder(ctx, adb, root, name)
		res.Pulled += pulled
		res.Pushed += pushed
		if err != nil && first == nil {
			first = err
		}
	}
	return res, first
}

func syncFolder(ctx context.Context, adb env.Adb, root, name string) (pulled, pushed int, err error) {
	remoteDir := androidStorage + "/" + name
	localDir := filepath.Join(root, name)

	out, rerr := adb.Run(ctx, "shell", "cd "+shellQuote(remoteDir)+" 2>/dev/null && find . -type f -exec stat -c '%s %Y %n' {} +")
	if rerr != nil && (strings.Contains(out, "error:") || strings.Contains(out, "no devices")) {
		return 0, 0, fmt.Errorf("lost contact with the emulator: %s", lastLine(out))
	}
	remote := parseRemote(out) // a missing folder simply lists nothing
	plan := planSync(listLocal(localDir), remote)

	var first error
	note := func(e error) {
		if first == nil {
			first = e
		}
	}
	for _, rel := range plan.pull {
		dst := filepath.Join(localDir, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(dst), 0o755); e != nil {
			note(e)
			continue
		}
		// Copy to a hidden temporary name first, so a half-copied file is never
		// mistaken for a real one and sent back to Android.
		tmp := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+partSuffix)
		if o, e := adb.Run(ctx, "pull", "-a", remoteDir+"/"+rel, tmp); e != nil {
			os.Remove(tmp)
			note(fmt.Errorf("could not copy %s from Android: %s", rel, lastLine(o)))
			continue
		}
		mt := time.Unix(remote[rel].MTime, 0)
		os.Chtimes(tmp, mt, mt)
		if e := os.Rename(tmp, dst); e != nil {
			os.Remove(tmp)
			note(e)
			continue
		}
		pulled++
	}
	for _, rel := range plan.push {
		src := filepath.Join(localDir, filepath.FromSlash(rel))
		dst := remoteDir + "/" + rel
		tmp := path.Join(path.Dir(dst), "."+path.Base(dst)+partSuffix)
		adb.Run(ctx, "shell", "mkdir -p "+shellQuote(path.Dir(dst)))
		if o, e := adb.Run(ctx, "push", src, tmp); e != nil {
			adb.Run(ctx, "shell", "rm -f "+shellQuote(tmp))
			note(fmt.Errorf("could not copy %s to Android: %s", rel, lastLine(o)))
			continue
		}
		if o, e := adb.Run(ctx, "shell", "mv -f "+shellQuote(tmp)+" "+shellQuote(dst)); e != nil {
			note(fmt.Errorf("could not finish copying %s to Android: %s", rel, lastLine(o)))
			continue
		}
		// Best effort: ask Android to show the new file in Gallery and Files.
		adb.Run(ctx, "shell", "am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d "+shellQuote("file://"+dst))
		pushed++
	}
	return pulled, pushed, first
}

// SyncLoop keeps the Desktop folder up to date for as long as ctx lives: it
// creates the folder right away, then syncs every few seconds while Android
// is running. It is cheap (a few adb calls) so it does not heat the laptop.
func (a *App) SyncLoop(ctx context.Context) {
	root := SyncDir()
	for _, name := range SyncFolders {
		os.MkdirAll(filepath.Join(root, name), 0o755)
	}
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if st := a.Status(ctx); !st.Running || !st.Booted {
			continue
		}
		res, err := a.Sync(ctx)
		switch {
		case err != nil && !warned:
			ui.Warnf("Desktop folder sync: %v", err)
			warned = true
		case err == nil:
			warned = false
		}
		if res.Pulled+res.Pushed > 0 {
			ui.Infof("Desktop folder synced: %d file(s) from Android, %d to Android.", res.Pulled, res.Pushed)
		}
	}
}
