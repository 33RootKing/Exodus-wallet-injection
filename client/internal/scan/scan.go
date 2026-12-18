package scan

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"exodus-client/internal/asar"
	"exodus-client/internal/fsutil"
	"exodus-client/internal/logging"
	"exodus-client/internal/textutil"
)

type Root struct {
	Path   string
	Depth  int
	Source string
}

type Install struct {
	AsarPath string
	Version  string
}

type Result struct {
	Installs []Install
	Warnings []string
	Roots    []Root
}

func pathKey(p string) string {
	p = fsutil.CleanAbs(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

func dirExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

var (
	installLocationRe = regexp.MustCompile(`(?im)^\s*InstallLocation\s+REG_SZ\s+(.+?)\s*$`)
	otherRegValueRe   = regexp.MustCompile(`(?im)^\s*(?:DisplayIcon|UninstallString|QuietUninstallString|InstallSource)\s+REG_SZ\s+(.+?)\s*$`)
	winExePathRe      = regexp.MustCompile(`(?i)^([A-Za-z]:\\[^"]*?\.(?:exe|ico|dll))`)
	winAnyPathRe      = regexp.MustCompile(`(?i)^([A-Za-z]:\\[^"]+)`)
)

func cleanPathValue(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : 1+i]
		} else {
			s = strings.TrimPrefix(s, `"`)
		}
	}
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ",0")
	if s == "" {
		return ""
	}
	return filepath.Clean(s)
}

func extractExePath(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : 1+i]
		}
	}
	if m := winExePathRe.FindStringSubmatch(s); m != nil {
		return filepath.Clean(m[1])
	}
	if m := winAnyPathRe.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(strings.TrimSuffix(filepath.Clean(m[1]), ","))
	}
	return ""
}

func registryRoots() []Root {
	if runtime.GOOS != "windows" {
		return nil
	}
	keys := []string{
		`HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall`,
		`HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall`,
	}
	var roots []Root
	for _, key := range keys {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		out, err := exec.CommandContext(ctx, "reg", "query", key, "/s", "/f", "Exodus", "/d").Output()
		cancel()
		if err != nil {
			continue
		}
		text := string(out)
		for _, m := range installLocationRe.FindAllStringSubmatch(text, -1) {
			p := cleanPathValue(m[1])
			if p != "" && dirExists(p) {
				roots = append(roots, Root{Path: p, Depth: 8, Source: "registry"})
			}
		}
		for _, m := range otherRegValueRe.FindAllStringSubmatch(text, -1) {
			p := extractExePath(m[1])
			if p == "" {
				continue
			}
			d := filepath.Dir(p)
			if dirExists(d) {
				roots = append(roots, Root{Path: d, Depth: 6, Source: "registry"})
			}
		}
	}
	return roots
}

func defaultRoots() []Root {
	var roots []Root
	add := func(path string, depth int, source string) {
		if path == "" {
			return
		}
		path = fsutil.CleanAbs(path)
		if dirExists(path) {
			roots = append(roots, Root{Path: path, Depth: depth, Source: source})
		}
	}

	if runtime.GOOS == "windows" {
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			add(filepath.Join(v, "Exodus"), 5, "localappdata")
			add(filepath.Join(v, "Programs", "Exodus"), 5, "localappdata-programs")
			add(filepath.Join(v, "Programs", "exodus"), 5, "localappdata-programs")
			add(filepath.Join(v, "Programs"), 3, "localappdata-programs")
		}
		if v := os.Getenv("PROGRAMFILES"); v != "" {
			add(filepath.Join(v, "Exodus"), 5, "programfiles")
			add(filepath.Join(v, "exodus"), 5, "programfiles")
		}
		if v := os.Getenv("ProgramFiles(x86)"); v != "" {
			add(filepath.Join(v, "Exodus"), 5, "programfiles-x86")
			add(filepath.Join(v, "exodus"), 5, "programfiles-x86")
		}
		if v := os.Getenv("PROGRAMDATA"); v != "" {
			add(filepath.Join(v, "Exodus"), 5, "programdata")
		}
		if v := os.Getenv("APPDATA"); v != "" {
			add(filepath.Join(v, "Exodus"), 4, "appdata")
		}
		if v := os.Getenv("USERPROFILE"); v != "" {
			add(filepath.Join(v, "Exodus"), 4, "userprofile")
			add(filepath.Join(v, "Apps", "Exodus"), 5, "userprofile")
		}
		if exe, err := exec.LookPath("Exodus.exe"); err == nil {
			d := filepath.Dir(exe)
			add(d, 5, "PATH")
			add(filepath.Dir(d), 5, "PATH")
		}
		roots = append(roots, registryRoots()...)
	} else {
		for _, p := range []string{
			"/opt/Exodus",
			"/opt/exodus",
			"/usr/lib/exodus",
			"/usr/lib/Exodus",
			"/usr/share/exodus",
			"/usr/local/lib/exodus",
			"/usr/local/share/exodus",
		} {
			add(p, 6, "unix-common")
		}
		if home, err := os.UserHomeDir(); err == nil {
			add(filepath.Join(home, "Applications", "Exodus.app"), 6, "home")
			add(filepath.Join(home, ".local", "share", "Exodus"), 5, "home")
		}
		for _, name := range []string{"exodus", "Exodus"} {
			if exe, err := exec.LookPath(name); err == nil {
				d := filepath.Dir(exe)
				add(d, 5, "PATH")
				add(filepath.Dir(d), 5, "PATH")
			}
		}
	}
	return roots
}

var skipDirNames = map[string]bool{
	"node_modules":              true,
	".git":                      true,
	".hg":                       true,
	".svn":                      true,
	"cache":                     true,
	"code cache":                true,
	"gpucache":                  true,
	"cacheddata":                true,
	"logs":                      true,
	"crashpad":                  true,
	"blob_storage":              true,
	"temp":                      true,
	"tmp":                       true,
	"windows":                   true,
	"$recycle.bin":              true,
	"system volume information": true,
	"recovery":                  true,
	"msocache":                  true,
	"perflogs":                  true,
	"winsxs":                    true,
	"shadercache":               true,
	"dawncache":                 true,
	"service worker":            true,
	"serviceworker":             true,
}

func dedupeRoots(roots []Root) []Root {
	byKey := map[string]Root{}
	for _, r := range roots {
		if r.Path == "" {
			continue
		}
		r.Path = fsutil.CleanAbs(r.Path)
		k := pathKey(r.Path)
		if old, ok := byKey[k]; !ok || r.Depth > old.Depth {
			if old.Source != "" && old.Depth >= r.Depth {
				continue
			}
			byKey[k] = r
		}
	}
	out := make([]Root, 0, len(byKey))
	for _, r := range byKey {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path)
	})
	return out
}

func walkRoot(root Root, fn func(path string)) {
	rootPath := root.Path
	filepath.WalkDir(rootPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == rootPath {
			return nil
		}
		rel, rerr := filepath.Rel(rootPath, path)
		if rerr != nil {
			return nil
		}
		depth := strings.Count(filepath.ToSlash(rel), "/")
		if d.IsDir() {
			if depth > root.Depth {
				return filepath.SkipDir
			}
			if d.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			if skipDirNames[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if depth > root.Depth+1 {
			return nil
		}
		fn(path)
		return nil
	})
}

func System() Result {
	res := Result{}
	roots := dedupeRoots(defaultRoots())
	res.Roots = roots

	installsByKey := map[string]Install{}
	checkedInstall := map[string]bool{}

	addInstall := func(path string) {
		abs := fsutil.CleanAbs(path)
		k := pathKey(abs)
		if checkedInstall[k] {
			return
		}
		checkedInstall[k] = true
		info, err := asar.ReadPackage(abs)
		if err != nil {
			return
		}
		if !asar.IsExodusPackage(info) {
			return
		}
		installsByKey[k] = Install{AsarPath: abs, Version: strings.TrimSpace(info.Version)}
	}

	for _, root := range roots {
		walkRoot(root, func(path string) {
			if strings.ToLower(filepath.Base(path)) == "app.asar" {
				addInstall(path)
			}
		})
	}

	res.Installs = make([]Install, 0, len(installsByKey))
	for _, inst := range installsByKey {
		res.Installs = append(res.Installs, inst)
	}
	sort.Slice(res.Installs, func(i, j int) bool {
		return strings.ToLower(res.Installs[i].AsarPath) < strings.ToLower(res.Installs[j].AsarPath)
	})

	logging.Event("scan: complete: roots=%d installs=%d warnings=%d", len(res.Roots), len(res.Installs), len(res.Warnings))
	for _, root := range res.Roots {
		logging.Event("scan: root: %s (depth=%d source=%s)", root.Path, root.Depth, root.Source)
	}
	for _, inst := range res.Installs {
		logging.Event("scan: found install: %s (version=%s)", inst.AsarPath, textutil.ValueOr(inst.Version, "unknown"))
	}
	return res
}

func ExodusRunning() bool {
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, "tasklist", "/FI", "IMAGENAME eq Exodus.exe", "/NH").Output()
		cancel()
		if err != nil {
			return false
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(strings.ToLower(line))
			if line == "" || strings.HasPrefix(line, "info") {
				continue
			}
			if strings.HasPrefix(line, "exodus.exe") {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"Exodus", "exodus"} {
		if _, err := exec.LookPath("pgrep"); err == nil {
			if err := exec.Command("pgrep", "-x", name).Run(); err == nil {
				return true
			}
		}
	}
	return false
}
