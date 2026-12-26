package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"reasonix/internal/config"
	"reasonix/internal/i18n"
	"reasonix/internal/netclient"

	"github.com/spf13/pflag"
	"golang.org/x/mod/semver"
)

const (
	ghOwner                = "keeyangyy"
	ghRepo                 = "reasonix-wails"
	ghAPIReleases          = "https://api.github.com/repos/" + ghOwner + "/" + ghRepo + "/releases?per_page=100"
	ghDownloadBase         = "https://github.com/" + ghOwner + "/" + ghRepo + "/releases/download"
	upgradeTimeout         = 60 * time.Second
	maxCLIReleaseAssetSize = int64(1 << 30)
)

// ghRelease is the subset of the GitHub release API response we need.
type ghRelease struct {
	TagName    string    `json:"tag_name"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	Assets     []ghAsset `json:"assets"`
}

// ghAsset is a single release asset.
type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

type cliReleaseChannel string

const (
	cliReleaseStable cliReleaseChannel = "stable"
)

var (
	stableCLITagPattern = regexp.MustCompile(`^v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)$`)
	sha256DigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// requiredCLIAssets are the binaries this repository's v* release
	// publishes for the CLI.
	requiredCLIAssets = [...]string{
		"reasonix-cli-windows-amd64.exe",
	}
)

func parseCLIReleaseChannel(value string) (cliReleaseChannel, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(cliReleaseStable), "preview", "canary", "beta", "next":
		return cliReleaseStable, nil
	default:
		return "", fmt.Errorf("release channel %q is unsupported; Reasonix now uses the official release", value)
	}
}

type cliUpgradeSyntax struct {
	checkOnly     bool
	force         bool
	positional    *cliReleaseChannel
	flagChannel   *cliReleaseChannel
	helpRequested bool
	helpText      string
}

// parseCLIUpgradeSyntax accepts the ergonomic positional channel while keeping
// --channel available for scripts. pflag's interspersed parsing allows both
// `upgrade preview --check` and `upgrade --check preview`.
func parseCLIUpgradeSyntax(args []string) (cliUpgradeSyntax, error) {
	fs := pflag.NewFlagSet("upgrade", pflag.ContinueOnError)
	fs.SetInterspersed(true)
	var parseOutput bytes.Buffer
	fs.SetOutput(&parseOutput)
	checkOnly := fs.Bool("check", false, "check for updates without installing")
	force := fs.Bool("force", false, "reinstall even if already on the latest version")
	channelValue := fs.String("channel", "", "deprecated compatibility option; updates use the official release")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return cliUpgradeSyntax{helpRequested: true, helpText: parseOutput.String()}, nil
		}
		return cliUpgradeSyntax{}, err
	}

	var positional *cliReleaseChannel
	if rest := fs.Args(); len(rest) > 1 {
		return cliUpgradeSyntax{}, fmt.Errorf("upgrade accepts at most one deprecated positional channel")
	} else if len(rest) == 1 {
		channel, err := parseCLIReleaseChannel(rest[0])
		if err != nil || strings.TrimSpace(rest[0]) == "" {
			if err == nil {
				err = fmt.Errorf("channel is required")
			}
			return cliUpgradeSyntax{}, err
		}
		positional = &channel
	}

	var flagChannel *cliReleaseChannel
	if fs.Changed("channel") {
		if strings.TrimSpace(*channelValue) == "" {
			return cliUpgradeSyntax{}, fmt.Errorf("--channel requires a legacy channel value")
		}
		channel, err := parseCLIReleaseChannel(*channelValue)
		if err != nil {
			return cliUpgradeSyntax{}, err
		}
		flagChannel = &channel
	}
	if positional != nil && flagChannel != nil && *positional != *flagChannel {
		return cliUpgradeSyntax{}, fmt.Errorf("conflicting release channels: positional %q and --channel %q", *positional, *flagChannel)
	}
	return cliUpgradeSyntax{
		checkOnly:   *checkOnly,
		force:       *force,
		positional:  positional,
		flagChannel: flagChannel,
	}, nil
}

func resolveCLIUpgradeChannel(syntax cliUpgradeSyntax, configured string) (cliReleaseChannel, bool, error) {
	configuredChannel, err := parseCLIReleaseChannel(config.NormalizeCLIUpdateChannel(configured))
	if err != nil {
		return "", false, err
	}
	if syntax.positional != nil {
		return *syntax.positional, *syntax.positional != configuredChannel, nil
	}
	if syntax.flagChannel != nil {
		return *syntax.flagChannel, false, nil
	}
	return configuredChannel, false, nil
}

var persistCLIReleaseChannel = func(channel cliReleaseChannel) error {
	path := config.UserConfigPath()
	unlock, err := config.LockConfigFileEdits(path)
	if err != nil {
		return err
	}
	defer unlock()
	cfg, err := config.LoadForEditReadOnlyStrict(path)
	if err != nil {
		return err
	}
	if err := cfg.SetCLIUpdateChannel(string(channel)); err != nil {
		return err
	}
	return cfg.SaveTo(path)
}

var loadCLIUpgradeConfig = config.Load

// upgradeCommand handles `reasonix upgrade` (and `reasonix update`).
func upgradeCommand(args []string, version string) int {
	syntax, err := parseCLIUpgradeSyntax(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, err)
		return 2
	}
	if syntax.helpRequested {
		fmt.Fprint(os.Stdout, syntax.helpText)
		return 0
	}

	// 1. Normalize running version.
	cur, ok := normalizeVersion(version)
	if !ok {
		fmt.Fprintf(os.Stderr, "%s %s\n", i18n.M.ErrorPrefix, i18n.M.UpgradeDevBuild)
		return 1
	}

	// 2. Build HTTP client using configured proxy.
	cfg, err := loadCLIUpgradeConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s cannot load config: %v\n", i18n.M.ErrorPrefix, err)
		return 1
	}
	if cfg == nil {
		fmt.Fprintf(os.Stderr, "%s cannot load config: empty result\n", i18n.M.ErrorPrefix)
		return 1
	}
	legacyConfigChannel := strings.TrimSpace(cfg.CLI.UpdateChannel)
	selectedChannel, persistChannel, err := resolveCLIUpgradeChannel(syntax, cfg.CLIUpdateChannel())
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, err)
		return 2
	}
	if persistChannel || legacyConfigChannel != "" {
		if err := persistCLIReleaseChannel(selectedChannel); err != nil {
			fmt.Fprintf(os.Stderr, "%s cannot save CLI update channel: %v\n", i18n.M.ErrorPrefix, err)
			return 1
		}
	}
	if syntax.positional != nil || syntax.flagChannel != nil || legacyConfigChannel != "" {
		fmt.Fprintln(os.Stderr, i18n.M.UpgradeChannelDeprecated)
	}
	spec := cfg.NetworkProxySpec()
	c, err := netclient.NewHTTPClient(spec, netclient.TransportOptions{
		ResponseHeaderTimeout: upgradeTimeout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", i18n.M.ErrorPrefix, err)
		return 1
	}
	c.CheckRedirect = validateCLIUpgradeRedirect

	// 3. Fetch latest release from GitHub API.
	fmt.Println(i18n.M.UpgradeChecking)
	rel, err := fetchLatestRelease(c, selectedChannel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s "+i18n.M.UpgradeFetchFailed+"\n", i18n.M.ErrorPrefix, err)
		return 1
	}

	// 4. Compare versions.
	latest := rel.TagName
	if !strings.HasPrefix(latest, "v") {
		latest = "v" + latest
	}
	if !semver.IsValid(latest) {
		fmt.Fprintf(os.Stderr, "%s "+i18n.M.UpgradeInvalidVersion+"\n", i18n.M.ErrorPrefix, latest)
		return 1
	}
	sameChannel := versionBelongsToCLIChannel(cur, selectedChannel)
	if latest == cur {
		if syntax.force {
			fmt.Println(i18n.M.UpgradeForcing)
		} else {
			fmt.Println(i18n.M.UpgradeAlreadyLatest)
			return 0
		}
	} else if !sameChannel || semver.Compare(latest, cur) > 0 {
		fmt.Printf(i18n.M.UpgradeAvailableFmt+"\n", cur, latest)
	} else if syntax.force {
		fmt.Println(i18n.M.UpgradeForcing)
	} else {
		fmt.Println(i18n.M.UpgradeAlreadyLatest)
		return 0
	}

	if syntax.checkOnly {
		return 0
	}

	// 5. Find the binary for the current platform.
	base := fmt.Sprintf("reasonix-%s-%s", runtime.GOOS, runtime.GOARCH)
	asset := findCLIPlatformAsset(rel, runtime.GOOS, runtime.GOARCH)
	if asset == nil {
		fmt.Fprintf(os.Stderr, "%s "+i18n.M.UpgradeNoAssetFmt+"\n", i18n.M.ErrorPrefix, base)
		return 1
	}

	// 6. Download the release binary.
	fmt.Printf(i18n.M.UpgradeDownloadingFmt+"\n", asset.Name, humanSize(asset.Size))
	binary, err := fetchBytesSized(c, asset.BrowserDownloadURL, asset.Size)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s "+i18n.M.UpgradeDownloadFailed+"\n", i18n.M.ErrorPrefix, err)
		return 1
	}

	// 7. Verify the SHA256 digest published in the release metadata — fail
	// closed: abort on any verification error.
	fmt.Println(i18n.M.UpgradeVerifying)
	if err := verifyAssetDigest(binary, asset.Digest); err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", i18n.M.ErrorPrefix, err)
		return 1
	}

	// 8. Replace the running binary.
	fmt.Println(i18n.M.UpgradeApplying)
	if err := replaceBinary(binary); err != nil {
		fmt.Fprintf(os.Stderr, "%s "+i18n.M.UpgradeApplyFailed+"\n", i18n.M.ErrorPrefix, err)
		return 1
	}

	fmt.Println(upgradeSuccessMessage(cur, latest))
	return 0
}

func upgradeSuccessMessage(cur, latest string) string {
	return fmt.Sprintf(i18n.M.UpgradeSuccessFmt, cur, latest)
}

// normalizeVersion returns v as valid semver ("vX.Y.Z") or ok=false for dev.
func normalizeVersion(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" || v == "dev" {
		return "", false
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return "", false
	}
	return semver.Canonical(v), true
}

// isCLITag reports whether a tag belongs to the CLI release namespace (v*).
// Tags like "desktop-v1.5.0" or "npm-v1.4.0" are excluded.
func isCLITag(tag string) bool {
	tag = strings.TrimSpace(tag)
	return len(tag) >= 2 && tag[0] == 'v' && tag[1] >= '0' && tag[1] <= '9'
}

func versionBelongsToCLIChannel(version string, channel cliReleaseChannel) bool {
	return channel == cliReleaseStable && stableCLITagPattern.MatchString(version)
}

func releaseBelongsToCLIChannel(rel ghRelease, channel cliReleaseChannel) bool {
	if !isCLITag(rel.TagName) || !versionBelongsToCLIChannel(rel.TagName, channel) {
		return false
	}
	// A release with push-permission API access also sees drafts; a draft is
	// unreleased work-in-progress and must never be offered as the latest.
	return !rel.Prerelease && !rel.Draft
}

func isHTTPSDownloadURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil &&
		parsed.Scheme == "https" &&
		parsed.Hostname() != "" &&
		parsed.User == nil
}

func isExpectedCLIAssetURL(raw, tag, name string) bool {
	if !isHTTPSDownloadURL(raw) {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	expectedPath := fmt.Sprintf("/%s/%s/releases/download/%s/%s", ghOwner, ghRepo, tag, name)
	return strings.EqualFold(parsed.Hostname(), "github.com") &&
		parsed.Port() == "" &&
		parsed.EscapedPath() == expectedPath &&
		parsed.RawQuery == "" &&
		parsed.Fragment == ""
}

func isTrustedCLIUpgradeRedirectHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func validateCLIUpgradeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("upgrade: stopped after 10 redirects")
	}
	if req == nil || req.URL == nil {
		return errors.New("upgrade: redirect has no target URL")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("upgrade: refusing redirect to non-HTTPS URL %q", req.URL.String())
	}
	if req.URL.Hostname() == "" {
		return fmt.Errorf("upgrade: refusing redirect without a hostname %q", req.URL.String())
	}
	if req.URL.User != nil {
		return fmt.Errorf("upgrade: refusing redirect with userinfo %q", req.URL.String())
	}
	if req.URL.Port() != "" || !isTrustedCLIUpgradeRedirectHost(req.URL.Hostname()) {
		return fmt.Errorf("upgrade: refusing redirect to untrusted host %q", req.URL.Host)
	}
	return nil
}

func validCLIAssetSize(size int64) bool {
	return size > 0 && size <= maxCLIReleaseAssetSize
}

func releaseHasCompleteCLIAssets(rel ghRelease) bool {
	required := make(map[string]struct{}, len(requiredCLIAssets))
	for _, name := range requiredCLIAssets {
		required[name] = struct{}{}
	}
	assets := make(map[string]bool, len(requiredCLIAssets))
	seen := make(map[string]bool, len(requiredCLIAssets))
	for _, asset := range rel.Assets {
		if _, ok := required[asset.Name]; !ok {
			continue
		}
		if seen[asset.Name] {
			return false
		}
		seen[asset.Name] = true
		if validCLIAssetSize(asset.Size) &&
			validCLIAssetDigest(asset.Digest) &&
			isExpectedCLIAssetURL(asset.BrowserDownloadURL, rel.TagName, asset.Name) {
			assets[asset.Name] = true
		}
	}
	for _, name := range requiredCLIAssets {
		if !assets[name] {
			return false
		}
	}
	return true
}

func validCLIAssetDigest(digest string) bool {
	return sha256DigestPattern.MatchString(strings.TrimSpace(digest))
}

// cliPlatformAssetName names the standalone CLI binary this repository's
// releases publish for one platform. Only Windows amd64 is published today.
func cliPlatformAssetName(goos, goarch string) string {
	if goos != "windows" || goarch != "amd64" {
		return ""
	}
	return "reasonix-cli-windows-amd64.exe"
}

func findCLIPlatformAsset(rel *ghRelease, goos, goarch string) *ghAsset {
	name := cliPlatformAssetName(goos, goarch)
	if name == "" {
		return nil
	}
	return findCLIReleaseAsset(rel, name)
}

func findCLIReleaseAsset(rel *ghRelease, name string) *ghAsset {
	if rel == nil || name == "" {
		return nil
	}
	for i := range rel.Assets {
		if rel.Assets[i].Name == name &&
			validCLIAssetSize(rel.Assets[i].Size) &&
			validCLIAssetDigest(rel.Assets[i].Digest) &&
			isExpectedCLIAssetURL(rel.Assets[i].BrowserDownloadURL, rel.TagName, name) {
			return &rel.Assets[i]
		}
	}
	return nil
}

// pickCLIRelease selects the highest strict tag in the requested public channel.
// Generic prereleases such as RCs remain internal and can never leak into Stable
// or masquerade as Preview. Incomplete releases are skipped so an interrupted
// publication cannot hide the previous complete release.
func pickCLIRelease(rels []ghRelease, channel cliReleaseChannel) *ghRelease {
	best := -1
	for i := range rels {
		if !releaseBelongsToCLIChannel(rels[i], channel) || !releaseHasCompleteCLIAssets(rels[i]) {
			continue
		}
		if best == -1 || semver.Compare(rels[i].TagName, rels[best].TagName) > 0 {
			best = i
		}
	}
	if best == -1 {
		return nil
	}
	return &rels[best]
}

// githubAPIToken returns the token to authenticate release lookups with.
// Anonymous GitHub API requests share a 60/hour quota per IP, which a NAT or
// office network exhausts long before one user's upgrades do (#4449).
func githubAPIToken() string {
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// githubRateLimitHint names the fix when a refusal is the anonymous quota
// rather than a broken request.
func githubRateLimitHint(resp *http.Response) string {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return ""
	}
	if resp.Header.Get("X-RateLimit-Remaining") != "0" {
		return ""
	}
	if githubAPIToken() != "" {
		return " (rate limited; retry after the window resets)"
	}
	return " (rate limited; set GITHUB_TOKEN to raise the quota)"
}

// fetchLatestRelease queries the GitHub Releases API and returns the newest
// strict CLI release in the selected public channel.
func fetchLatestRelease(c *http.Client, channel cliReleaseChannel) (*ghRelease, error) {
	req, err := http.NewRequest(http.MethodGet, ghAPIReleases, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "reasonix-cli")
	if token := githubAPIToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API: %s%s", resp.Status, githubRateLimitHint(resp))
	}

	var rels []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return nil, err
	}

	if rel := pickCLIRelease(rels, channel); rel != nil {
		return rel, nil
	}
	return nil, fmt.Errorf("no %s CLI release found in recent GitHub releases", channel)
}

func fetchBytesSized(c *http.Client, url string, expectedSize int64) ([]byte, error) {
	if !validCLIAssetSize(expectedSize) {
		return nil, fmt.Errorf("GET %s: invalid expected asset size %d", url, expectedSize)
	}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, expectedSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != expectedSize {
		return nil, fmt.Errorf("GET %s: downloaded size mismatch: got %d want %d", url, len(data), expectedSize)
	}
	return data, nil
}

// verifyAssetDigest checks that data matches the release metadata's
// "sha256:<hex>" digest.
func verifyAssetDigest(data []byte, digest string) error {
	digest = strings.TrimSpace(digest)
	if !validCLIAssetDigest(digest) {
		return fmt.Errorf("release asset digest is missing or not a sha256 digest: %q", digest)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	want := strings.TrimPrefix(digest, "sha256:")
	if !strings.EqualFold(got, want) {
		return fmt.Errorf(i18n.M.UpgradeChecksumMismatchFmt, got, want)
	}
	return nil
}

// replaceBinary writes newBin to the running executable's path atomically.
//
// On Unix this is a simple temp-file + rename. On Windows the running
// executable is memory-mapped and cannot be overwritten directly, so we
// rename it aside to .reasonix.old first, then place the new binary.
// The .old file is cleaned up best-effort (Windows may still hold a lock
// on it; we hide it in that case).
func replaceBinary(newBin []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	resolved, err := resolveSymlinks(exe)
	if err != nil {
		return fmt.Errorf("resolve symlinks: %w", err)
	}

	dir := filepath.Dir(resolved)
	base := filepath.Base(resolved)
	tmpPath := filepath.Join(dir, fmt.Sprintf(".%s.new", base))

	// Write new binary to .new temp file.
	if err := os.WriteFile(tmpPath, newBin, 0o755); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("write temp: %w", err)
	}

	if runtime.GOOS == "windows" {
		return commitWindows(resolved, tmpPath, base, dir)
	}

	// Unix: atomic rename .new → target.
	if err := os.Rename(tmpPath, resolved); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

// commitWindows performs the two-phase rename on Windows:
//  1. Rename running exe → .old (allowed while running)
//  2. Rename .new → target
//  3. Best-effort remove .old (hide if still locked)
func commitWindows(target, newPath, base, dir string) error {
	oldPath := filepath.Join(dir, fmt.Sprintf(".%s.old", base))

	// Remove any leftover .old from a previous update.
	_ = os.Remove(oldPath)

	// Move the running executable aside.
	if err := os.Rename(target, oldPath); err != nil {
		os.Remove(newPath)
		return fmt.Errorf("rename running exe aside: %w", err)
	}

	// Move the new binary into place.
	if err := os.Rename(newPath, target); err != nil {
		// Rollback: try to restore the old binary.
		if rerr := os.Rename(oldPath, target); rerr != nil {
			return fmt.Errorf("replace failed (%w); rollback also failed: %w", err, rerr)
		}
		return fmt.Errorf("rename new binary: %w", err)
	}

	// Best-effort cleanup of the old binary.
	if err := os.Remove(oldPath); err != nil {
		// Windows may hold a lock; hide the file so it doesn't clutter the dir.
		hideFileWindows(oldPath)
	}
	return nil
}

// resolveSymlinks follows symlinks; falls back to the original path on error.
func resolveSymlinks(p string) (string, error) {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p, nil
	}
	return r, nil
}

// humanSize returns a human-readable byte size.
func humanSize(b int64) string {
	const (
		_KiB = 1024
		_MiB = 1024 * _KiB
	)
	switch {
	case b >= _MiB:
		return fmt.Sprintf("%.1f MiB", float64(b)/float64(_MiB))
	case b >= _KiB:
		return fmt.Sprintf("%.1f KiB", float64(b)/float64(_KiB))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
