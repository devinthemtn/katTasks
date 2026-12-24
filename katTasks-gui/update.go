package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devinthemtn/katTasks/internal/atomicfile"
)

const (
	// releasesAPI is the GitHub endpoint for the newest published release.
	releasesAPI = "https://api.github.com/repos/devinthemtn/katTasks/releases/latest"

	checksumsFile = "checksums.txt"

	checkEvery      = 24 * time.Hour
	checkTimeout    = 15 * time.Second
	downloadTimeout = 10 * time.Minute
)

// UpdateInfo is what CheckUpdate found.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	// Newer is true when Latest is newer than Current. A dev build is never
	// told it is behind: there is nothing to compare.
	Newer bool `json:"newer"`
	// Dev is true when Current isn't a release's version.
	Dev bool `json:"dev"`
	// CanInstall is true when this platform can install the update itself
	// (Linux archives, Windows installer). Otherwise ReleaseURL is the way.
	CanInstall bool   `json:"canInstall"`
	ReleaseURL string `json:"releaseUrl"`
}

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type ghRelease struct {
	Tag    string    `json:"tag_name"`
	URL    string    `json:"html_url"`
	Assets []ghAsset `json:"assets"`
}

// releaseCache is the last answer from GitHub, kept on disk so that opening
// the app often still asks only once a day.
type releaseCache struct {
	Checked time.Time `json:"checked"`
	Release ghRelease `json:"release"`
}

// updater finds, downloads and installs releases of katTasks.
type updater struct {
	version      string
	api          string
	cache        string // the releaseCache file; "" keeps none
	goos, goarch string

	checking   sync.Mutex
	installing sync.Mutex
}

func newUpdater(version string) *updater {
	u := &updater{version: version, api: releasesAPI, goos: runtime.GOOS, goarch: runtime.GOARCH}
	if dir, err := os.UserCacheDir(); err == nil {
		u.cache = filepath.Join(dir, "katTasks", "update.json")
	}
	return u
}

// CheckUpdate looks for a newer release. It asks GitHub at most once a day,
// unless fresh is set.
func (s *TasksService) CheckUpdate(fresh bool) (UpdateInfo, error) { return s.upd.check(fresh) }

// InstallUpdate downloads the newest release, checks it against the
// release's checksums and installs it: on Linux it replaces the programs and
// restarts, on Windows it starts the installer. Either way the app then
// quits.
func (s *TasksService) InstallUpdate() error {
	if err := s.upd.install(); err != nil {
		return err
	}
	go func() {
		time.Sleep(300 * time.Millisecond) // let the call return to the page
		if a := s.app(); a != nil {
			a.Quit()
		}
	}()
	return nil
}

func (u *updater) check(fresh bool) (UpdateInfo, error) {
	_, release := parseVersion(u.version)
	info := UpdateInfo{Current: u.version, Dev: !release}
	rel, err := u.latest(fresh)
	if err != nil {
		return info, err
	}
	names := u.assetNames(rel.Tag)
	info.Latest = strings.TrimPrefix(rel.Tag, "v")
	info.Newer = newerThan(rel.Tag, u.version)
	info.CanInstall = len(names) > 0 && findAsset(rel, checksumsFile) != nil
	for _, n := range names {
		info.CanInstall = info.CanInstall && findAsset(rel, n) != nil
	}
	info.ReleaseURL = rel.URL
	return info, nil
}

// latest returns the newest release, from the cache if that is recent.
func (u *updater) latest(fresh bool) (*ghRelease, error) {
	u.checking.Lock()
	defer u.checking.Unlock()
	if !fresh {
		if rel := u.cached(); rel != nil {
			return rel, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	resp, err := get(ctx, u.api)
	if err != nil {
		return nil, fmt.Errorf("checking for updates: %w", err)
	}
	defer resp.Body.Close()
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("checking for updates: %w", err)
	}
	if rel.Tag == "" {
		return nil, errors.New("checking for updates: GitHub's answer names no release")
	}
	u.remember(rel)
	return &rel, nil
}

func (u *updater) cached() *ghRelease {
	b, err := os.ReadFile(u.cache)
	if err != nil {
		return nil
	}
	var c releaseCache
	if json.Unmarshal(b, &c) != nil || c.Release.Tag == "" {
		return nil
	}
	// A time in the future is a clock that has since been set back.
	if age := time.Since(c.Checked); age < 0 || age >= checkEvery {
		return nil
	}
	return &c.Release
}

// remember saves the answer. Failing to only means asking again sooner.
func (u *updater) remember(rel ghRelease) {
	if u.cache == "" {
		return
	}
	b, err := json.Marshal(releaseCache{Checked: time.Now(), Release: rel})
	if err != nil || os.MkdirAll(filepath.Dir(u.cache), 0o755) != nil {
		return
	}
	_ = atomicfile.Write(u.cache, b, 0o644)
}

// parseVersion reads x.y.z from a tag or a git describe string (v2.4.0,
// 2.4.0, 2.4.0-3-gabc123-dirty). ok is false for "dev", a bare commit and
// Go's v0.0.0-… for a build without a version.
func parseVersion(v string) (n [3]int, ok bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, false
		}
		n[i] = x
	}
	return n, n != [3]int{}
}

// newerThan reports whether latest is a higher x.y.z than current.
func newerThan(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// assetNames are the release files this platform installs from: the Windows
// installer, or the Linux desktop app's and terminal app's archives. It is
// empty where the app can't update itself.
func (u *updater) assetNames(tag string) []string {
	v := strings.TrimPrefix(tag, "v")
	switch {
	case u.goos == "windows" && u.goarch == "amd64":
		return []string{"katTasks-" + v + "-windows-amd64-setup.exe"}
	case u.goos == "linux" && (u.goarch == "amd64" || u.goarch == "arm64"):
		end := "_" + v + "_linux_" + u.goarch + ".tar.gz"
		return []string{"katTasks-gui" + end, "katTasks" + end}
	}
	return nil
}

func findAsset(rel *ghRelease, name string) *ghAsset {
	for i := range rel.Assets {
		if rel.Assets[i].Name == name {
			return &rel.Assets[i]
		}
	}
	return nil
}

func (u *updater) install() error {
	if !u.installing.TryLock() {
		return errors.New("the update is already being installed")
	}
	defer u.installing.Unlock()

	rel, err := u.latest(true)
	if err != nil {
		return err
	}
	if !newerThan(rel.Tag, u.version) {
		return fmt.Errorf("katTasks %s is already the newest", u.version)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	dir := filepath.Dir(exe)

	tmp, err := os.MkdirTemp("", "katTasks-update-")
	if err != nil {
		return err
	}
	if u.goos == "windows" {
		files, err := u.fetch(rel, u.assetNames(rel.Tag), tmp)
		if err == nil {
			// The installer replaces the running exe, so it must outlive
			// us (and tmp with it); its last page offers to start katTasks.
			if err = startInstaller(files[0], installerArgs(dir)); err != nil {
				err = fmt.Errorf("starting the installer: %w", err)
			}
		}
		if err != nil {
			os.RemoveAll(tmp)
		}
		return err
	}
	defer os.RemoveAll(tmp)
	if err := u.installArchives(rel, exe, tmp); err != nil {
		return err
	}
	if err := relaunch(exe, os.Args[1:]); err != nil {
		return fmt.Errorf("updated to %s, but restarting failed (start katTasks again): %w", rel.Tag, err)
	}
	return nil
}

// installerArgs points the installer at dir if it installed this copy.
// Anywhere else (an exe unpacked into Downloads, say) it uses its own
// default: its uninstaller deletes the whole folder it installed into.
func installerArgs(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "uninstall.exe")); err != nil {
		return ""
	}
	return "/D=" + dir
}

// fetch downloads the named release files into dir and checks each against
// the release's checksums.
func (u *updater) fetch(rel *ghRelease, names []string, dir string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	sumsAsset := findAsset(rel, checksumsFile)
	if len(names) == 0 || sumsAsset == nil {
		return nil, fmt.Errorf("%s has no download for %s/%s: see %s", rel.Tag, u.goos, u.goarch, rel.URL)
	}
	sums, err := fetchChecksums(ctx, sumsAsset.URL)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range names {
		asset := findAsset(rel, name)
		if asset == nil {
			return nil, fmt.Errorf("%s has no %s: see %s", rel.Tag, name, rel.URL)
		}
		want := sums[name]
		if want == "" {
			return nil, fmt.Errorf("%s has no line for %s", checksumsFile, name)
		}
		file := filepath.Join(dir, name)
		if err := download(ctx, asset.URL, file, want); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// fetchChecksums reads a sha256sum file: file name to SHA-256.
func fetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	resp, err := get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("downloading the update: %w", err)
	}
	defer resp.Body.Close()
	sums := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 {
			sums[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("downloading the update: %w", err)
	}
	return sums, nil
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "katTasks-gui")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return resp, nil
}

// download saves url to path and fails unless its SHA-256 is want.
func download(ctx context.Context, url, path, want string) error {
	resp, err := get(ctx, url)
	if err != nil {
		return fmt.Errorf("downloading the update: %w", err)
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("downloading the update: %w", err)
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("%s doesn't match its checksum; nothing was changed", filepath.Base(path))
	}
	return nil
}

// installArchives replaces exe, the running katTasks-gui whatever its file is
// called, and katTasks if it is in the same folder. Both are downloaded,
// checked and written beside the old ones before either is renamed into
// place, which is safe while the old one runs.
func (u *updater) installArchives(rel *ghRelease, exe, tmp string) error {
	dir := filepath.Dir(exe)
	names := u.assetNames(rel.Tag)
	programs, targets := []string{"katTasks-gui"}, []string{exe}
	// A link is left alone: that katTasks is installed somewhere else.
	cli := filepath.Join(dir, "katTasks")
	if fi, err := os.Lstat(cli); err == nil && fi.Mode().IsRegular() && cli != exe {
		programs, targets = append(programs, "katTasks"), append(targets, cli)
	} else if len(names) > 1 {
		names = names[:1]
	}
	files, err := u.fetch(rel, names, tmp)
	if err != nil {
		return err
	}
	staged := make([]string, 0, len(programs))
	defer func() {
		for _, s := range staged {
			os.Remove(s) // already gone once renamed
		}
	}()
	for i, p := range programs {
		s, err := stageProgram(files[i], p, dir)
		if err != nil {
			return err
		}
		staged = append(staged, s)
	}
	for i, p := range programs {
		if err := os.Rename(staged[i], targets[i]); err != nil {
			return fmt.Errorf("replacing %s: %w", p, err)
		}
	}
	return nil
}

// stageProgram unpacks program from a release archive into a temporary file
// in dir and returns its path.
func stageProgram(archive, program, dir string) (string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("reading the update: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("the update has no %s in it", program)
		}
		if err != nil {
			return "", fmt.Errorf("reading the update: %w", err)
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == program {
			break
		}
	}
	out, err := os.CreateTemp(dir, "."+program+"-update-")
	if err != nil {
		return "", fmt.Errorf("can't write to %s (installed by a package manager? update it there): %w", dir, err)
	}
	_, err = io.Copy(out, tr)
	if err == nil {
		err = out.Chmod(0o755)
	}
	if err == nil {
		err = out.Sync() // so a crash can't leave an empty program
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(out.Name())
		return "", fmt.Errorf("writing %s: %w", program, err)
	}
	return out.Name(), nil
}
