// SPDX-License-Identifier: Apache-2.0

package sysupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const DefaultReleasesAPIURL = "https://api.github.com/repos/khavibadrian26/KideaOS-Beta/releases"

// ReleaseCandidate represents a downloadable official KideaOS Linux package release.
type ReleaseCandidate struct {
	Version        string `json:"version"`
	TagName        string `json:"tagName"`
	Commit         string `json:"commit,omitempty"`
	PublishedAt    string `json:"publishedAt"`
	Prerelease     bool   `json:"prerelease"`
	Arch           string `json:"arch"`
	AssetName      string `json:"assetName"`
	DownloadURL    string `json:"downloadUrl"`
	SizeBytes      int64  `json:"sizeBytes"`
	ExpectedSHA256 string `json:"expectedSha256"`
	ReleaseURL     string `json:"releaseUrl"`
}

type ghReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghRelease struct {
	TagName         string           `json:"tag_name"`
	Draft           bool             `json:"draft"`
	Prerelease      bool             `json:"prerelease"`
	PublishedAt     string           `json:"published_at"`
	HTMLURL         string           `json:"html_url"`
	TargetCommitish string           `json:"target_commitish"`
	Assets          []ghReleaseAsset `json:"assets"`
}

func ReleasesAPIURL() string {
	if v := strings.TrimSpace(os.Getenv("KIDEA_UPDATE_RELEASES_URL")); v != "" {
		return v
	}
	return DefaultReleasesAPIURL
}

func validateDownloadURL(rawURL string, allowLoopbackHTTP bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("URL unduhan tidak valid: %w", err)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if allowLoopbackHTTP {
			host := strings.ToLower(u.Hostname())
			if host == "127.0.0.1" || host == "localhost" || host == "::1" {
				return nil
			}
		}
		return fmt.Errorf("URL unduhan wajib menggunakan HTTPS: %q", rawURL)
	default:
		return fmt.Errorf("skema URL tidak didukung: %q", u.Scheme)
	}
}

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second}
}

func fetchSHA256Text(ctx context.Context, client *http.Client, shaURL string, allowLoopbackHTTP bool) (string, error) {
	if err := validateDownloadURL(shaURL, allowLoopbackHTTP); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shaURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "KideaOS-Updater/0.5")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("gagal mengunduh checksum .sha256: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gagal mengunduh .sha256 (HTTP %d)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(strings.TrimSpace(string(raw)))
	if len(fields) == 0 {
		return "", fmt.Errorf("berkas .sha256 kosong")
	}
	sum := strings.ToLower(fields[0])
	if !IsValidSHA256Hex(sum) {
		return "", fmt.Errorf("format SHA-256 tidak valid: %q", sum)
	}
	return sum, nil
}

// CheckLatestRelease queries the GitHub Releases API for the highest SemVer non-draft release
// providing `kidea-os-linux-<arch>.tar.gz` and its `.sha256` checksum.
func CheckLatestRelease(
	ctx context.Context,
	client *http.Client,
	apiURL, currentVersion, currentCommit, arch string,
	includePrerelease bool,
) (*ReleaseCandidate, bool, error) {
	if client == nil {
		client = defaultHTTPClient()
	}
	if strings.TrimSpace(apiURL) == "" {
		apiURL = ReleasesAPIURL()
	}
	if arch != "amd64" && arch != "arm64" {
		return nil, false, fmt.Errorf("arsitektur pembaruan OTA belum didukung: %q", arch)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "KideaOS-Updater/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("gagal menghubungi server rilis: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("server rilis mengembalikan HTTP %d", resp.StatusCode)
	}

	var releases []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&releases); err != nil {
		return nil, false, fmt.Errorf("gagal mengurai daftar rilis: %w", err)
	}

	wantAsset := fmt.Sprintf("kidea-os-linux-%s.tar.gz", arch)
	wantSHA := wantAsset + ".sha256"
	allowLoopback := strings.HasPrefix(apiURL, "http://127.0.0.1") || strings.HasPrefix(apiURL, "http://localhost")

	var best *ReleaseCandidate
	var bestSHAURL string
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		if rel.Prerelease && !includePrerelease {
			continue
		}
		ver := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
		if ver == "" {
			continue
		}
		var tarAsset, shaAsset *ghReleaseAsset
		for i := range rel.Assets {
			switch rel.Assets[i].Name {
			case wantAsset:
				tarAsset = &rel.Assets[i]
			case wantSHA:
				shaAsset = &rel.Assets[i]
			}
		}
		if tarAsset == nil || shaAsset == nil {
			continue
		}
		if err := validateDownloadURL(tarAsset.BrowserDownloadURL, allowLoopback); err != nil {
			continue
		}
		cand := &ReleaseCandidate{
			Version:     ver,
			TagName:     rel.TagName,
			Commit:      rel.TargetCommitish,
			PublishedAt: rel.PublishedAt,
			Prerelease:  rel.Prerelease,
			Arch:        arch,
			AssetName:   tarAsset.Name,
			DownloadURL: tarAsset.BrowserDownloadURL,
			SizeBytes:   tarAsset.Size,
			ReleaseURL:  rel.HTMLURL,
		}
		if best == nil || CompareVersions(cand.Version, best.Version) > 0 {
			best = cand
			bestSHAURL = shaAsset.BrowserDownloadURL
		}
	}

	if best == nil {
		return nil, false, nil
	}

	shaHex, err := fetchSHA256Text(ctx, client, bestSHAURL, allowLoopback)
	if err != nil {
		return nil, false, err
	}
	best.ExpectedSHA256 = shaHex

	cmp := CompareVersions(best.Version, currentVersion)
	updateAvailable := cmp > 0
	return best, updateAvailable, nil
}

// DownloadAndStageRelease downloads a candidate tarball, verifies its outer SHA-256,
// internal SHA256SUMS, and ELF64 binaries, and atomically places it inside updatesDir.
func DownloadAndStageRelease(
	ctx context.Context,
	client *http.Client,
	cand ReleaseCandidate,
	updatesDir string,
	allowLoopbackHTTP bool,
) (string, BundleManifest, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	if err := validateDownloadURL(cand.DownloadURL, allowLoopbackHTTP); err != nil {
		return "", BundleManifest{}, err
	}
	wantSHA := strings.ToLower(strings.TrimSpace(cand.ExpectedSHA256))
	if !IsValidSHA256Hex(wantSHA) {
		return "", BundleManifest{}, fmt.Errorf("expectedSha256 kandidat tidak valid")
	}
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return "", BundleManifest{}, fmt.Errorf("gagal membuat direktori staging pembaruan: %w", err)
	}
	_ = os.Chmod(updatesDir, 0o755)

	stagedName := fmt.Sprintf("kidea-os-linux-%s-%s.tar.gz", cand.Arch, wantSHA[:12])
	stagedPath := filepath.Join(updatesDir, stagedName)
	if manifest, err := InspectAndVerifyBundle(stagedPath, wantSHA, cand.Arch); err == nil {
		return stagedName, manifest, nil
	}

	partPath := stagedPath + ".part"
	_ = os.Remove(partPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand.DownloadURL, nil)
	if err != nil {
		return "", BundleManifest{}, err
	}
	req.Header.Set("User-Agent", "KideaOS-Updater/0.5")
	resp, err := client.Do(req)
	if err != nil {
		return "", BundleManifest{}, fmt.Errorf("gagal mengunduh paket pembaruan: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", BundleManifest{}, fmt.Errorf("unduhan paket mengembalikan HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", BundleManifest{}, fmt.Errorf("gagal membuat berkas sementara: %w", err)
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, MaxArchiveBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, fmt.Errorf("gagal menyimpan paket unduhan: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, closeErr
	}
	if n > MaxArchiveBytes {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, fmt.Errorf("ukuran paket unduhan melebihi batas %d byte", MaxArchiveBytes)
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if gotSHA != wantSHA {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, fmt.Errorf("SHA-256 unduhan tidak cocok: diharapkan %s, dihitung %s", wantSHA, gotSHA)
	}

	manifest, err := InspectAndVerifyBundle(partPath, wantSHA, cand.Arch)
	if err != nil {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, err
	}
	if err := os.Chmod(partPath, 0o644); err != nil {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, err
	}
	if err := os.Rename(partPath, stagedPath); err != nil {
		_ = os.Remove(partPath)
		return "", BundleManifest{}, fmt.Errorf("gagal memublikasikan arsip staging: %w", err)
	}
	return stagedName, manifest, nil
}
