// SPDX-License-Identifier: GPL-3.0-or-later

package selfupdate

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/netcfg"
)

// ErrNoSpace means the disk cannot hold the package and the unpacked folder.
var ErrNoSpace = errors.New("磁盘空间不足，无法下载更新")

// spaceMargin is kept free on top of the package and the unpacked files.
const spaceMargin = 64 << 20

// Updater 从 CDN 或 GitHub 获取签名更新，在运行版本旁暂存新版。
type Updater struct {
	HTTP       *http.Client
	Repository string
	PublicKey  ed25519.PublicKey
	Layout     Layout
	// FreeSpace reports free bytes on the volume holding a path; nil uses
	// the operating system.
	FreeSpace func(string) (uint64, error)
}

func (u *Updater) assetURL(tag, name string) string {
	if tag == "" {
		return "https://github.com/" + u.Repository + "/releases/latest/download/" + name
	}
	return "https://github.com/" + u.Repository + "/releases/download/" + tag + "/" + name
}

const (
	cdnOrigin           = "https://dl.oddward.org"
	downloadIdleTimeout = 25 * time.Second
)

// 每次操作重新读取网络偏好。显式启用的 GitHub 镜像由 netcfg 改写原始地址。
func (u *Updater) useCDN() bool {
	if u.Repository != buildinfo.Repository || u.HTTP == nil {
		return false
	}
	network, ok := u.HTTP.Transport.(*netcfg.Network)
	return !ok || !network.Settings().Mirror
}

// CheckURL 也供连通性诊断探测当前首选的更新入口。
func (u *Updater) CheckURL() string {
	if u.useCDN() {
		return cdnOrigin + "/updates/latest.json"
	}
	return u.assetURL("", ManifestAsset)
}

// Check 只比较通过公钥验签的版本。没有公钥时不发请求。
func (u *Updater) Check(ctx context.Context) (Manifest, bool, error) {
	if len(u.PublicKey) != ed25519.PublicKeySize {
		return Manifest{}, false, errMissing
	}
	m, err := u.latestManifest(ctx)
	if err != nil {
		return Manifest{}, false, err
	}
	v, _ := ParseVersion(m.Version)
	return m, v.Compare(u.Layout.Version) > 0, nil
}

func (u *Updater) latestManifest(ctx context.Context) (Manifest, error) {
	source := u.assetURL("", ManifestAsset)
	if first := u.CheckURL(); first != source {
		for _, url := range []string{first, first + "?mirror=global"} {
			if ctx.Err() != nil {
				return Manifest{}, ctx.Err()
			}
			attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
			m, err := u.cdnManifest(attempt, url)
			cancel()
			if err == nil {
				return m, nil
			}
		}
	}
	if ctx.Err() != nil {
		return Manifest{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := u.fetch(ctx, source, maxManifest)
	if err != nil {
		return Manifest{}, err
	}
	sig, err := u.fetch(ctx, u.assetURL("", SignatureAsset), maxSignature)
	if err != nil {
		return Manifest{}, err
	}
	return Verify(data, sig, u.PublicKey, u.Repository)
}

func (u *Updater) cdnManifest(ctx context.Context, url string) (Manifest, error) {
	// 外层只用于传输两份原文。限制转义后的总大小，拆开后仍按原协议验签。
	body, err := u.fetch(ctx, url, 2*(maxManifest+maxSignature)+128)
	if err != nil {
		return Manifest{}, err
	}
	var pair struct{ Manifest, Signature string }
	if err := json.Unmarshal(body, &pair); err != nil {
		return Manifest{}, err
	}
	return Verify([]byte(pair.Manifest), []byte(pair.Signature), u.PublicKey, u.Repository)
}

// Stage makes app-<version> ready beside the running version: it downloads
// the package, checks its digest, unpacks exactly the listed files, checks
// each one and only then renames the folder into place. progress, if set,
// receives downloaded bytes.
func (u *Updater) Stage(ctx context.Context, m Manifest, progress func(done, total int64)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := m.validate(u.Repository); err != nil {
		return "", err
	}
	root := u.Layout.Root
	dir := filepath.Join(root, appPrefix+m.Version)
	if filepath.Clean(dir) == filepath.Clean(u.Layout.Dir) {
		return "", errors.New("selfupdate: refusing to restage the running version")
	}
	if _, err := os.Lstat(dir); err == nil {
		if verifyDir(dir, m) == nil {
			return dir, nil
		}
		if err := removeOwned(root, dir); err != nil {
			return "", err
		}
	}
	if err := u.ensureSpace(root, m); err != nil {
		return "", err
	}
	pkg, err := u.download(ctx, m, progress)
	if err != nil {
		return "", err
	}
	defer os.Remove(pkg)
	staging, err := os.MkdirTemp(root, appPrefix+m.Version+partialInfix+"*")
	if err != nil {
		return "", err
	}
	if err := unpack(ctx, pkg, staging, m); err != nil {
		removeOwned(root, staging)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(staging, readyMarker), []byte(m.Version), 0o600); err != nil {
		removeOwned(root, staging)
		return "", err
	}
	if err := os.Rename(staging, dir); err != nil {
		removeOwned(root, staging)
		return "", err
	}
	return dir, nil
}

func (u *Updater) ensureSpace(root string, m Manifest) error {
	need := uint64(m.Package.Size) + spaceMargin
	for _, f := range m.Files {
		need += uint64(f.Size)
	}
	free := u.FreeSpace
	if free == nil {
		free = freeSpace
	}
	have, err := free(root)
	if err != nil {
		return err
	}
	if have < need {
		return fmt.Errorf("%w：需要 %d MB，可用 %d MB", ErrNoSpace, need>>20, have>>20)
	}
	return nil
}

func (u *Updater) client() *http.Client {
	c := *u.HTTP
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("selfupdate: refusing a non-HTTPS redirect")
		}
		if len(via) >= 10 {
			return errors.New("selfupdate: too many redirects")
		}
		return nil
	}
	return &c
}

func (u *Updater) open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Oddward/"+u.Layout.Version.String())
	res, err := u.client().Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("selfupdate: %s returned %s", url, res.Status)
	}
	return res, nil
}

func (u *Updater) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	res, err := u.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errUnsafe
	}
	return body, nil
}

func (u *Updater) packageURLs(m Manifest) []string {
	tag := "v" + m.Version
	source := u.assetURL(tag, m.Package.Name)
	if !u.useCDN() || strings.Contains(m.Version, "-") || m.Package.Name != "oddward-"+m.Version+"-app.zip" {
		return []string{source}
	}
	cdn := cdnOrigin + "/releases/" + tag + "/" + m.Package.SHA256 + "/" + m.Package.Name
	return []string{cdn, cdn + "?mirror=global", source}
}

// 每条线路使用独立的临时文件，只有长度与摘要都匹配的包才可用于解压。
func (u *Updater) download(ctx context.Context, m Manifest, progress func(done, total int64)) (string, error) {
	dir := filepath.Join(u.Layout.Root, updatesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var lastErr error
	for _, url := range u.packageURLs(m) {
		pkg, err := u.downloadFrom(ctx, url, dir, m, progress)
		if err == nil {
			return pkg, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		// 本地文件错误无法靠切换下载源修复。
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return "", err
		}
		lastErr = err
	}
	return "", lastErr
}

func (u *Updater) downloadFrom(ctx context.Context, url, dir string, m Manifest, progress func(done, total int64)) (string, error) {
	// 只限制无进度的等待时间，低速但持续下载的连接可以完成。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(downloadIdleTimeout, cancel)
	defer timer.Stop()
	res, err := u.open(ctx, url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	f, err := os.CreateTemp(dir, m.Package.SHA256+".zip"+partialInfix+"*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	h := sha256.New()
	w := &progressWriter{ctx: ctx, w: io.MultiWriter(f, h), total: m.Package.Size, report: progress, timer: timer}
	n, err := io.Copy(w, io.LimitReader(res.Body, m.Package.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && (n != m.Package.Size || hex.EncodeToString(h.Sum(nil)) != m.Package.SHA256) {
		err = errors.New("selfupdate: package does not match the signed manifest")
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

type progressWriter struct {
	ctx    context.Context
	w      io.Writer
	timer  *time.Timer
	done   int64
	total  int64
	report func(done, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.w.Write(b)
	p.timer.Reset(downloadIdleTimeout)
	p.done += int64(n)
	if p.report != nil {
		p.report(p.done, p.total)
	}
	return n, err
}

// VerifyPackage 在发行汇总时走与客户端一致的完整校验，临时解包目录不参与版本切换。
func VerifyPackage(ctx context.Context, pkg string, m Manifest) error {
	if err := fileMatches(pkg, FileEntry{Path: m.Package.Name, Size: m.Package.Size, SHA256: m.Package.SHA256}); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "oddward-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	return unpack(ctx, pkg, dir, m)
}

// unpack 只解包清单中列出的文件。
func unpack(ctx context.Context, pkg, dir string, m Manifest) error {
	r, err := zip.OpenReader(pkg)
	if err != nil {
		return err
	}
	defer r.Close()
	want := map[string]FileEntry{}
	for _, f := range m.Files {
		want[strings.ToLower(f.Path)] = f
	}
	seen := map[string]bool{}
	for _, zf := range r.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.HasSuffix(zf.Name, "/") && zf.UncompressedSize64 == 0 {
			continue // directory entry; files below are checked on their own
		}
		key := strings.ToLower(zf.Name)
		entry, ok := want[key]
		if !ok || seen[key] || path.Clean(zf.Name) != zf.Name || !zf.Mode().IsRegular() {
			return fmt.Errorf("selfupdate: package holds an unlisted entry %q", zf.Name)
		}
		seen[key] = true
		if err := extract(zf, filepath.Join(dir, filepath.FromSlash(entry.Path)), entry); err != nil {
			return err
		}
	}
	if len(seen) != len(want) {
		return errors.New("selfupdate: package is missing listed files")
	}
	return nil
}

func extract(zf *zip.File, dst string, entry FileEntry) error {
	if zf.UncompressedSize64 != uint64(entry.Size) {
		return fmt.Errorf("selfupdate: %s does not match the signed manifest", entry.Path)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	src, err := zf.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(src, entry.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && (n != entry.Size || hex.EncodeToString(h.Sum(nil)) != entry.SHA256) {
		err = fmt.Errorf("selfupdate: %s does not match the signed manifest", entry.Path)
	}
	return err
}

// verifyDir accepts an existing folder only if it is ready, not failed, and
// holds exactly the manifest's files with matching digests.
func verifyDir(dir string, m Manifest) error {
	if !regular(filepath.Join(dir, readyMarker)) || regular(filepath.Join(dir, failedMarker)) {
		return errors.New("selfupdate: folder is not ready")
	}
	want := map[string]FileEntry{}
	for _, f := range m.Files {
		want[strings.ToLower(f.Path)] = f
	}
	found := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Type()&fs.ModeSymlink != 0 {
				return errors.New("selfupdate: link inside app folder")
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		switch rel {
		case readyMarker, healthyMarker:
			return nil
		}
		entry, ok := want[strings.ToLower(rel)]
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("selfupdate: unexpected %s", rel)
		}
		found++
		return fileMatches(p, entry)
	})
	if err != nil {
		return err
	}
	if found != len(want) {
		return errors.New("selfupdate: app folder is incomplete")
	}
	return nil
}

func fileMatches(p string, entry FileEntry) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, entry.Size+1))
	if err != nil {
		return err
	}
	if n != entry.Size || hex.EncodeToString(h.Sum(nil)) != entry.SHA256 {
		return fmt.Errorf("selfupdate: %s differs from the manifest", entry.Path)
	}
	return nil
}
