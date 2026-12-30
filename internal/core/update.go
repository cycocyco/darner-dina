package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// UpdateRepo is the GitHub repository whose releases carry the signed
	// update files. It must stay in sync with updates.github in mygo.json.
	UpdateRepo = "cycocyco/darner-dina"
	// UpdatePublicKey is the Ed25519 public key the installed app trusts
	// (updates.publicKey in mygo.json). The private key never lives in the
	// repository.
	UpdatePublicKey = "KQXgNW2QyQIw5lpIHNRzXdrIZUtYu4q+wRLOBObW6sc="
	// LauncherVersion is the running launcher version. It must stay in
	// sync with version in mygo.json; the MyGo build embeds the same value
	// into App.Version().
	LauncherVersion = "0.8.0"
	// UpdateCheckTimeout bounds a whole update check: proxy detection,
	// manifest download and parsing.
	UpdateCheckTimeout = 8 * time.Second
	// updateManifestMaxSize mirrors the updater's 1 MiB manifest limit.
	updateManifestMaxSize = 1 << 20
)

var (
	// updateTargetName is the target whose manifest the running build
	// reads, matching MyGo's update target (GOOS-GOARCH).
	updateTargetName = func() string { return runtime.GOOS + "-" + runtime.GOARCH }
	// updateCurrentVersion is compared against the manifest's version.
	updateCurrentVersion = LauncherVersion
	// updateCheckTimeout is a variable so tests can shorten it.
	updateCheckTimeout = UpdateCheckTimeout
	// updateManifestURL is a variable so tests can point at a local server.
	updateManifestURL = func() string {
		return latestManifestURL(UpdateRepo, updateTargetName())
	}
)

// UpdateInfo is a newer version found by CheckUpdate.
type UpdateInfo struct {
	// Version is the newer version from the signed update manifest.
	Version string
	// Notes is the release notes (Markdown) carried by the manifest.
	Notes string
	// Date is when the update was built, when the manifest carries one.
	Date time.Time
	// URL is the update archive URL named by the manifest.
	URL string
}

// updateManifest is the subset of update-<target>.json the check reads.
type updateManifest struct {
	Version    string `json:"version"`
	Notes      string `json:"notes"`
	Date       string `json:"date"`
	URL        string `json:"url"`
	Signature2 string `json:"signature2"`
}

// CheckUpdate asks the latest GitHub release for this platform's manifest
// and returns the newer version and its notes, or the zero UpdateInfo and
// false when the app is up to date or the check failed.
//
// The check has a total timeout of 8 seconds, including proxy detection and
// the manifest download. Failures, timeouts, HTTP errors and malformed
// manifests are silent: they return no update. The manifest URL is tried
// officially first, then through mirror prefixes (see updateCandidates).
// Signature verification of the update
// files is left to MyGo's Updater when the update is installed.
func CheckUpdate(ctx context.Context) (UpdateInfo, bool) {
	info, status := CheckUpdateDetailed(ctx)
	return info, status == UpdateAvailable
}

// UpdateCheckStatus distinguishes the three outcomes of an update check
// so the UI can give honest feedback: a newer version exists, the running
// version is already the latest, or the update server could not be
// reached (or its manifest could not be used).
type UpdateCheckStatus int

const (
	UpdateUnreachable UpdateCheckStatus = iota
	UpdateLatest
	UpdateAvailable
)

// CheckUpdateDetailed is CheckUpdate with the outcome spelled out.
func CheckUpdateDetailed(ctx context.Context) (UpdateInfo, UpdateCheckStatus) {
	if ctx == nil {
		ctx = context.Background()
	}
	return checkUpdateDetailed(ctx, nil, updateManifestURL(), updateCurrentVersion, updateCheckTimeout)
}

// checkUpdate is CheckUpdate with injectable client, manifest URL, current
// version and timeout, so tests can exercise it without the network.
func checkUpdate(ctx context.Context, client *http.Client, manifestURL, current string, timeout time.Duration) (UpdateInfo, bool) {
	info, status := checkUpdateDetailed(ctx, client, manifestURL, current, timeout)
	return info, status == UpdateAvailable
}

func checkUpdateDetailed(ctx context.Context, client *http.Client, manifestURL, current string, timeout time.Duration) (UpdateInfo, UpdateCheckStatus) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	if client == nil {
		client = ProxyHTTPClient(timeout)
	}
	src := &ProxyUpdateSource{client: client, manifestURL: manifestURL}
	body, err := src.Manifest(ctx, false)
	if err != nil {
		return UpdateInfo{}, UpdateUnreachable
	}
	defer body.Close()

	var m updateManifest
	dec := json.NewDecoder(io.LimitReader(body, updateManifestMaxSize))
	if err := dec.Decode(&m); err != nil {
		return UpdateInfo{}, UpdateUnreachable
	}
	// The updater requires these fields too; a manifest without signature2
	// cannot be installed by this MyGo.
	if m.Version == "" || m.URL == "" || m.Signature2 == "" {
		return UpdateInfo{}, UpdateUnreachable
	}
	if CompareVersions(m.Version, current) <= 0 {
		return UpdateInfo{}, UpdateLatest
	}
	info := UpdateInfo{Version: m.Version, Notes: m.Notes, URL: m.URL}
	if m.Date != "" {
		info.Date, _ = time.Parse(time.RFC3339, m.Date)
	}
	return info, UpdateAvailable
}

// ProxyUpdateSource is a MyGo update source (mygo.UpdateSource) that
// fetches the manifest and update files through the given HTTP client, so
// that MyGo's Updater can use the proxy found by DetectProxies while still
// verifying the signatures of the downloaded files itself.
//
// Wire it into the app with:
//
//	mygo.Updater.SetSource(core.NewProxyUpdateSource(core.ProxyHTTPClient(core.UpdateCheckTimeout)))
//
// The type does not import package mygo; it satisfies mygo.UpdateSource
// structurally.
type ProxyUpdateSource struct {
	client      *http.Client
	repo        string
	target      string
	manifestURL string // explicit override, mainly for tests
	apiBase     string
	githubBase  string
}

// NewProxyUpdateSource returns an update source that downloads through
// client. A nil client uses ProxyHTTPClient(UpdateCheckTimeout).
func NewProxyUpdateSource(client *http.Client) *ProxyUpdateSource {
	if client == nil {
		client = ProxyHTTPClient(UpdateCheckTimeout)
	}
	return &ProxyUpdateSource{
		client:     client,
		repo:       UpdateRepo,
		target:     updateTargetName(),
		apiBase:    "https://api.github.com",
		githubBase: "https://github.com",
	}
}

// Manifest returns the update manifest of the running platform. For a
// stable check it reads update-<target>.json from the latest GitHub
// release; with prereleases true it asks the GitHub API for the newest
// non-draft release tagged v* and reads the manifest of that release.
func (s *ProxyUpdateSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	rawURL := s.manifestURL
	if rawURL == "" {
		repo := s.repo
		if repo == "" {
			repo = UpdateRepo
		}
		target := s.target
		if target == "" {
			target = updateTargetName()
		}
		base := s.githubBase
		if base == "" {
			base = "https://github.com"
		}
		if prereleases {
			tag, err := s.highestTag(ctx, repo)
			if err != nil {
				return nil, err
			}
			rawURL = releaseManifestURLAt(base, repo, tag, target)
		} else {
			rawURL = latestManifestURLAt(base, repo, target)
		}
	}
	return s.Open(ctx, rawURL)
}

// updateCandidates returns the URLs Open tries for one update file, in
// order: the official GitHub URL first (through the detected proxy), then
// the same public ghproxy-style mirror prefixes the runtime downloads use.
// Mirrors only prefix github.com / raw.githubusercontent.com URLs; MyGo's
// signature verification still decides whether downloaded bytes install,
// so a tampered mirror response is rejected downstream.
func updateCandidates(rawURL string) []string {
	if !strings.HasPrefix(rawURL, "https://github.com/") &&
		!strings.HasPrefix(rawURL, "https://raw.githubusercontent.com/") {
		return []string{rawURL}
	}
	out := make([]string, 0, len(mirrorPrefixes)+1)
	out = append(out, rawURL)
	for _, prefix := range mirrorPrefixes {
		out = append(out, prefix+rawURL)
	}
	return out
}

// Open returns the file at url, which the manifest names (the update
// archive or a delta), through the source's HTTP client. The official URL
// is tried first; on failure the mirror prefixes are tried in order (see
// updateCandidates). MyGo's Updater verifies the file's signature after
// downloading it.
func (s *ProxyUpdateSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client := s.client
	if client == nil {
		client = ProxyHTTPClient(UpdateCheckTimeout)
	}
	var lastErr error
	for _, candidate := range updateCandidates(rawURL) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "mygo-updater")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("GET %s: %s", candidate, resp.Status)
			continue
		}
		return resp.Body, nil
	}
	return nil, lastErr
}

// highestTag returns the newest non-draft release tag of repo tagged v*
// with a parseable version, through the GitHub API.
func (s *ProxyUpdateSource) highestTag(ctx context.Context, repo string) (string, error) {
	apiBase := s.apiBase
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	var best, bestVersion string
	for page := 1; page <= 3; page++ {
		u := apiBase + "/repos/" + repo + "/releases?per_page=30&page=" + strconv.Itoa(page)
		body, err := s.Open(ctx, u)
		if err != nil {
			return "", err
		}
		var releases []struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		err = json.NewDecoder(io.LimitReader(body, updateManifestMaxSize)).Decode(&releases)
		body.Close()
		if err != nil {
			return "", err
		}
		for _, r := range releases {
			if r.Draft {
				continue
			}
			v, ok := strings.CutPrefix(r.Tag, "v")
			if !ok || v == "" || v[0] < '0' || v[0] > '9' {
				continue
			}
			if best == "" || CompareVersions(v, bestVersion) > 0 {
				best, bestVersion = r.Tag, v
			}
		}
		if len(releases) < 30 {
			break
		}
	}
	if best == "" {
		return "", errors.New("core: no published release tagged v*")
	}
	return best, nil
}

func latestManifestURL(repo, target string) string {
	return latestManifestURLAt("https://github.com", repo, target)
}

func latestManifestURLAt(base, repo, target string) string {
	return strings.TrimSuffix(base, "/") + "/" + repo + "/releases/latest/download/" + url.PathEscape("update-"+target+".json")
}

func releaseManifestURLAt(base, repo, tag, target string) string {
	return strings.TrimSuffix(base, "/") + "/" + repo + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape("update-"+target+".json")
}
