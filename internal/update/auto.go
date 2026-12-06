package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"spinui/internal/config"
)

// AutoEnabled reports whether releases install by themselves: automatic
// checks are on and SPINUI_NO_AUTO_UPDATE isn't set.
func AutoEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SPINUI_NO_AUTO_UPDATE")))
	return Enabled() && (v == "" || v == "0" || v == "false" || v == "no")
}

// lockStale is how old an install lock may be before it is taken to belong
// to a spinui that stopped mid-install. Installs give up after 10 minutes.
const lockStale = 15 * time.Minute

// autoFailed holds the releases this process failed to install by itself, so
// a folder it can't write isn't downloaded into again every hour.
var autoFailed sync.Map

// AutoInstall installs the latest release over target when it is newer than
// current, without asking: the terminal UI and the browser IDE call it when
// they start and every hour after. It returns the version now on disk, put
// there by this call or by another spinui, or "" when there is nothing to
// do: a source build, auto-update turned off, no newer release, or another
// spinui installing it right now. It asks GitHub at most once an hour.
func AutoInstall(ctx context.Context, current, target string) (string, error) {
	if !IsRelease(current) || !AutoEnabled() {
		return "", nil
	}
	st, err := Check(ctx, current, false)
	if err != nil || !st.Available {
		return "", err
	}
	if _, failed := autoFailed.Load(st.Latest); failed {
		return "", nil
	}
	// Another spinui (a terminal UI, the IDE, `spinui update`) may have
	// installed it already.
	if v, ok := InstalledUpdate(); ok && !Newer(st.Latest, v) {
		return v, nil
	}
	unlock, ok := lockInstall()
	if !ok {
		return "", nil
	}
	defer unlock()
	if v, ok := InstalledUpdate(); ok && !Newer(st.Latest, v) {
		return v, nil
	}
	rel, err := Latest(ctx, current)
	if err != nil {
		return "", err
	}
	if !Newer(rel.Tag, current) {
		return "", nil
	}
	installed, err := Install(ctx, rel, target, current)
	if err != nil {
		autoFailed.Store(rel.Tag, true)
		return "", fmt.Errorf("installing %s: %w", rel.Tag, err)
	}
	return installed, nil
}

// lockInstall keeps two spinuis from installing at once: each terminal UI
// and the IDE look for updates on their own. ok is false while another holds
// the lock.
func lockInstall() (unlock func(), ok bool) {
	path, err := config.Path("update.lock")
	if err != nil {
		return nil, false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false
	}
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(path) }, true
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, false
		}
		info, statErr := os.Stat(path)
		if statErr != nil || time.Since(info.ModTime()) < lockStale {
			return nil, false
		}
		os.Remove(path) // left by a spinui that stopped mid-install
	}
	return nil, false
}
