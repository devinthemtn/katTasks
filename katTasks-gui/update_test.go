package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNewerThan(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v2.5.0", "2.4.0", true},
		{"v2.4.1", "v2.4.0", true},
		{"v2.10.0", "2.9.9", true},
		{"v2.4.0", "2.4.0", false},
		{"v2.4.0", "2.4.0-4-gabc123-dirty", false},
		{"v2.5.0", "2.4.0-4-gabc123-dirty", true},
		{"v2.3.0", "2.4.0", false},
		{"v2.5.0", "dev", false},
		{"v2.5.0", "65b538e", false},
		{"v2.5.0", "0.0.0-20261214101112-a5538fa00000", false},
	} {
		if got := newerThan(c.latest, c.current); got != c.want {
			t.Errorf("newerThan(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestAssetNames(t *testing.T) {
	for _, c := range []struct {
		goos, goarch string
		want         []string
	}{
		{"windows", "amd64", []string{"katTasks-2.4.0-windows-amd64-setup.exe"}},
		{"linux", "arm64", []string{"katTasks-gui_2.4.0_linux_arm64.tar.gz", "katTasks_2.4.0_linux_arm64.tar.gz"}},
		{"windows", "arm64", nil},
		{"darwin", "arm64", nil},
	} {
		u := &updater{goos: c.goos, goarch: c.goarch}
		if got := u.assetNames("v2.4.0"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s/%s: %q, want %q", c.goos, c.goarch, got, c.want)
		}
	}
}

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: "dir/" + name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

const (
	guiArchive = "katTasks-gui_2.5.0_linux_amd64.tar.gz"
	cliArchive = "katTasks_2.5.0_linux_amd64.tar.gz"
)

// fakeGitHub serves release v2.5.0 with files, and counts the checks.
func fakeGitHub(t *testing.T, files map[string][]byte) (u *updater, checks *int) {
	t.Helper()
	checks = new(int)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			*checks++
			rel := ghRelease{Tag: "v2.5.0", URL: "https://example.com/v2.5.0"}
			for name := range files {
				rel.Assets = append(rel.Assets, ghAsset{Name: name, URL: srv.URL + "/" + name})
			}
			json.NewEncoder(w).Encode(rel)
			return
		}
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &updater{version: "2.4.0", api: srv.URL + "/latest", goos: "linux", goarch: "amd64",
		cache: filepath.Join(t.TempDir(), "cache", "update.json")}, checks
}

func releaseFiles(t *testing.T) map[string][]byte {
	files := map[string][]byte{
		guiArchive: archive(t, map[string]string{"katTasks-gui": "new gui", "README.md": "x"}),
		cliArchive: archive(t, map[string]string{"katTasks": "new cli", "README.md": "x"}),
	}
	var sums strings.Builder
	for name, b := range files {
		h := sha256.Sum256(b)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(h[:]), name)
	}
	files[checksumsFile] = []byte(sums.String())
	return files
}

func TestCheckAsksOnceADay(t *testing.T) {
	u, checks := fakeGitHub(t, releaseFiles(t))
	check := func(fresh bool, want int) {
		t.Helper()
		info, err := u.check(fresh)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Newer || !info.CanInstall || info.Dev || info.Latest != "2.5.0" || info.Current != "2.4.0" {
			t.Errorf("info %+v", info)
		}
		if *checks != want {
			t.Errorf("GitHub asked %d times, want %d", *checks, want)
		}
	}
	setChecked := func(at time.Time) {
		t.Helper()
		b, err := os.ReadFile(u.cache)
		if err != nil {
			t.Fatal(err)
		}
		var c releaseCache
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		c.Checked = at
		b, _ = json.Marshal(c)
		os.WriteFile(u.cache, b, 0o644)
	}
	check(false, 1)
	check(false, 1)
	check(true, 2)
	setChecked(time.Now().Add(-25 * time.Hour))
	check(false, 3)
	setChecked(time.Now().Add(time.Hour))
	check(false, 4)
	os.WriteFile(u.cache, []byte("{nonsense"), 0o644)
	check(false, 5)
}

func TestCheckWithoutADownload(t *testing.T) {
	u, _ := fakeGitHub(t, releaseFiles(t))
	u.goos = "darwin"
	if info, err := u.check(false); err != nil || !info.Newer || info.CanInstall || info.ReleaseURL == "" {
		t.Errorf("macOS: %+v %v", info, err)
	}
	u.version = "dev"
	if info, err := u.check(false); err != nil || info.Newer || !info.Dev {
		t.Errorf("dev build: %+v %v", info, err)
	}
	u.api += "/missing"
	if _, err := u.check(true); err == nil {
		t.Error("no error for a 404")
	}
}

func programs(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("old"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// wantFiles fails unless dir holds exactly these files.
func wantFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		got[e.Name()] = string(b)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
}

func TestInstallArchives(t *testing.T) {
	gui := "katTasks-gui"
	install := func(files map[string][]byte, dir string) error {
		u, _ := fakeGitHub(t, files)
		rel, err := u.latest(true)
		if err != nil {
			t.Fatal(err)
		}
		return u.installArchives(rel, filepath.Join(dir, gui), t.TempDir())
	}

	dir := programs(t, "katTasks-gui", "katTasks")
	if err := install(releaseFiles(t), dir); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, dir, map[string]string{"katTasks-gui": "new gui", "katTasks": "new cli"})

	// The terminal app isn't added where it wasn't.
	dir = programs(t, "katTasks-gui")
	if err := install(releaseFiles(t), dir); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, dir, map[string]string{"katTasks-gui": "new gui"})

	// A renamed program is the one replaced, so the restart runs the new one.
	gui = "kt"
	dir = programs(t, "kt", "katTasks")
	if err := install(releaseFiles(t), dir); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, dir, map[string]string{"kt": "new gui", "katTasks": "new cli"})
	gui = "katTasks-gui"

	old := map[string]string{"katTasks-gui": "old", "katTasks": "old"}
	for name, spoil := range map[string]func(map[string][]byte){
		"bad checksum":     func(f map[string][]byte) { f[cliArchive] = append(f[cliArchive], 'x') },
		"no checksums":     func(f map[string][]byte) { delete(f, checksumsFile) },
		"no checksum line": func(f map[string][]byte) { f[checksumsFile] = nil },
		"no second file":   func(f map[string][]byte) { delete(f, cliArchive) },
		"program missing from the second archive": func(f map[string][]byte) {
			b := archive(t, map[string]string{"README.md": "x"})
			h := sha256.Sum256(b)
			f[cliArchive] = b
			f[checksumsFile] = append(f[checksumsFile], (hex.EncodeToString(h[:]) + "  " + cliArchive + "\n")...)
		},
	} {
		files := releaseFiles(t)
		spoil(files)
		dir := programs(t, "katTasks-gui", "katTasks")
		if err := install(files, dir); err == nil {
			t.Errorf("%s: no error", name)
		}
		wantFiles(t, dir, old)
	}
}

// The uninstaller deletes the folder it's in, so the installer is only
// pointed at a folder it already owns.
func TestInstallerArgs(t *testing.T) {
	if got := installerArgs(programs(t, "katTasks-gui.exe")); got != "" {
		t.Errorf("portable copy: %q", got)
	}
	dir := programs(t, "katTasks-gui.exe", "uninstall.exe")
	if got := installerArgs(dir); got != "/D="+dir {
		t.Errorf("installed copy: %q", got)
	}
}
