package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"exodus-client/internal/asar"
	"exodus-client/internal/logging"
)

var (
	owner       = "33RootKing"
	repo        = "Exodus-wallet-injection"
	apiBase     = "https://api.github.com"
	rawBase     = "https://raw.githubusercontent.com"
	branchCache = ""
)

const userAgent = "google chrom / 420 69"

type contentEntry struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	DownloadURL string `json:"download_url"`
}

type AsarFile struct {
	Version string
	Name    string
	URL     string
}

func apiGet(endpoint string, timeout time.Duration) ([]byte, error) {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		desc := strings.TrimSpace(string(body))
		if len(desc) > 200 {
			desc = desc[:200]
		}
		return nil, fmt.Errorf("GitHub API request failed for %s: HTTP %s %s", endpoint, resp.Status, desc)
	}
	return body, nil
}

func branch() (string, error) {
	if branchCache != "" {
		return branchCache, nil
	}
	endpoint := apiBase + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	body, err := apiGet(endpoint, 30*time.Second)
	if err != nil {
		return "", err
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("parse GitHub repository info: %w", err)
	}
	if strings.TrimSpace(info.DefaultBranch) == "" {
		return "", errors.New("GitHub repository default branch is empty")
	}
	branchCache = strings.TrimSpace(info.DefaultBranch)
	return branchCache, nil
}

func parseVersionParts(version string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimSpace(strings.TrimSuffix(version, ".asar")), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func compareVersions(a, b string) int {
	pa, okA := parseVersionParts(a)
	pb, okB := parseVersionParts(b)
	if okA && okB {
		for i := 0; i < 3; i++ {
			if pa[i] != pb[i] {
				if pa[i] < pb[i] {
					return -1
				}
				return 1
			}
		}
		return 0
	}
	return strings.Compare(a, b)
}

func listAsars(kind string) ([]AsarFile, error) {
	branchName, err := branch()
	if err != nil {
		return nil, err
	}
	endpoint := apiBase + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/contents/asars/" + url.PathEscape(kind) + "?ref=" + url.QueryEscape(branchName)
	body, err := apiGet(endpoint, 30*time.Second)
	if err != nil {
		return nil, err
	}
	var entries []contentEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("parse GitHub asars/%s listing: %w", kind, err)
	}
	var files []AsarFile
	for _, entry := range entries {
		if entry.Type != "" && entry.Type != "file" {
			continue
		}
		if !strings.HasSuffix(entry.Name, ".asar") {
			continue
		}
		version := strings.TrimSuffix(entry.Name, ".asar")
		if _, ok := parseVersionParts(version); !ok {
			continue
		}
		downloadURL := strings.TrimSpace(entry.DownloadURL)
		if downloadURL == "" {
			downloadURL = rawBase + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
				"/" + url.PathEscape(branchName) + "/asars/" + url.PathEscape(kind) + "/" + url.PathEscape(entry.Name)
		}
		files = append(files, AsarFile{Version: version, Name: entry.Name, URL: downloadURL})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no asar files found in GitHub repo asars/%s", kind)
	}
	sort.Slice(files, func(i, j int) bool {
		return compareVersions(files[i].Version, files[j].Version) < 0
	})
	return files, nil
}

func selectAsar(files []AsarFile, wantedVersion, kind string) (AsarFile, bool, error) {
	if len(files) == 0 {
		return AsarFile{}, false, fmt.Errorf("no %s asars available in GitHub database", kind)
	}
	wanted := strings.TrimSpace(wantedVersion)
	if wanted != "" {
		for _, file := range files {
			if file.Version == wanted {
				return file, false, nil
			}
		}
	}
	return files[len(files)-1], true, nil
}

func downloadAsar(file AsarFile, kind string) (*asar.Source, error) {
	if logging.DebugEnabled {
		logging.Printf("Fetching %s asar v%s from GitHub: %s\n", kind, file.Version, file.URL)
	}
	logging.Event("github: downloading %s asar version=%s url=%s", kind, file.Version, file.URL)
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, file.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download GitHub %s asar: %w", kind, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download GitHub %s asar: HTTP %s", kind, resp.Status)
	}
	const maxSize = 512 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read GitHub %s asar: %w", kind, err)
	}
	if len(data) > maxSize {
		return nil, errors.New("GitHub asar is too large")
	}
	sourceKind := "patched"
	if kind == "raw" {
		sourceKind = "original"
	}
	return asar.LoadSourceFromBytes(data, "github asars/"+kind+"/"+file.Name, sourceKind)
}

func EnsureSource(kind, wantedVersion string, files *[]AsarFile, cache map[string]*asar.Source) (*asar.Source, error) {
	if *files == nil {
		listed, err := listAsars(kind)
		if err != nil {
			logging.Event("github: list asars/%s failed: %v", kind, err)
			return nil, err
		}
		*files = listed
		names := make([]string, 0, len(listed))
		for _, f := range listed {
			names = append(names, f.Version)
		}
		logging.Event("github: available asars/%s versions: %s", kind, strings.Join(names, ", "))
		if logging.DebugEnabled {
			logging.Printf("GitHub asars/%s versions: %s\n", kind, strings.Join(names, ", "))
		}
	}
	file, fallback, err := selectAsar(*files, wantedVersion, kind)
	if err != nil {
		return nil, err
	}
	wanted := strings.TrimSpace(wantedVersion)
	if fallback {
		if wanted == "" {
			if logging.DebugEnabled {
				logging.Printf("warning: installed version unknown; using latest %s asar %s from GitHub\n", kind, file.Version)
			}
			logging.Event("github: installed version unknown; using latest %s asar version=%s", kind, file.Version)
		} else {
			if logging.DebugEnabled {
				logging.Printf("warning: no %s asar for installed version %s in GitHub database; using latest %s\n", kind, wanted, file.Version)
			}
			logging.Event("github: no %s asar for installed version %s; using latest %s", kind, wanted, file.Version)
		}
	} else {
		logging.Event("github: selected %s asar version=%s for installed version=%s", kind, file.Version, wanted)
	}
	cacheKey := kind + ":" + file.Version
	if cache != nil {
		if src, ok := cache[cacheKey]; ok {
			return src, nil
		}
	}
	src, err := downloadAsar(file, kind)
	if err != nil {
		logging.Event("github: download %s asar version=%s failed: %v", kind, file.Version, err)
		return nil, err
	}
	if actual := strings.TrimSpace(src.Info.Version); actual != "" && actual != file.Version {
		return nil, fmt.Errorf("GitHub %s asar version mismatch: file=%s package=%s", kind, file.Version, actual)
	}
	if cache != nil {
		cache[cacheKey] = src
	}
	logging.Event("github %s: %s version=%s size=%d sha256=%s", kind, src.Label, src.Info.Version, src.Size, src.Hash)
	return src, nil
}
