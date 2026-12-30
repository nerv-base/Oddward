// SPDX-License-Identifier: GPL-3.0-or-later

// Updatesign creates the update signing key and signs release manifests.
// It is release tooling, not part of the shipped launcher.
//
//	updatesign keygen
//	updatesign release -app DIR -version X.Y.Z -notes FILE -out DIR
//	updatesign verify -version X.Y.Z -notes FILE -out DIR
//
// release reads the private key from ODDWARD_UPDATE_KEY and refuses to sign
// unless it matches the public key compiled into this build.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen()
	case "release", "verify":
		fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		var o options
		if fs.Name() == "release" {
			fs.StringVar(&o.app, "app", "", "app folder to package")
		}
		fs.StringVar(&o.version, "version", "", "release version without v")
		fs.StringVar(&o.notes, "notes", "", "UTF-8 release notes file")
		fs.StringVar(&o.out, "out", "", "output folder")
		fs.Parse(os.Args[2:])
		o.repository, o.publicKey = buildinfo.Repository, buildinfo.UpdatePublicKey
		if fs.Name() == "verify" {
			err = verifyRelease(o)
		} else {
			o.privateKey, o.now = os.Getenv("ODDWARD_UPDATE_KEY"), time.Now
			err = release(o)
		}
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "updatesign:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: updatesign keygen | (release -app DIR | verify) -version X.Y.Z -notes FILE -out DIR")
	os.Exit(2)
}

func keygen() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	fmt.Println("public:  " + base64.StdEncoding.EncodeToString(pub))
	fmt.Println("private: " + base64.StdEncoding.EncodeToString(priv.Seed()))
	return nil
}

type options struct {
	app, version, notes, out string
	repository, publicKey    string
	privateKey               string
	now                      func() time.Time
}

// release packs the app folder and writes the package, update.json and
// update.json.sig into out.
func release(o options) error {
	pub, err := selfupdate.ParsePublicKey(o.publicKey)
	if err != nil {
		return err
	}
	if pub == nil {
		return errors.New("this build has no update public key; run scripts/new-update-key.ps1 and commit the public key first")
	}
	seed, err := base64.StdEncoding.DecodeString(o.privateKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("ODDWARD_UPDATE_KEY must be the base64 private seed printed by keygen")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	if !pub.Equal(priv.Public()) {
		return errors.New("ODDWARD_UPDATE_KEY does not match the public key compiled into this build")
	}
	if _, err := selfupdate.ParseVersion(o.version); err != nil {
		return err
	}
	notes, err := os.ReadFile(o.notes)
	if err != nil {
		return err
	}
	var pkg bytes.Buffer
	files, err := selfupdate.Pack(o.app, &pkg)
	if err != nil {
		return err
	}
	name := "oddward-" + o.version + "-app.zip"
	m := selfupdate.Manifest{Schema: 1, Repository: o.repository, Version: o.version,
		Published: o.now().UTC().Format(time.RFC3339), Notes: string(bytes.TrimSpace(notes)),
		Package: selfupdate.Asset{Name: name, Size: int64(pkg.Len()), SHA256: sha(pkg.Bytes())}, Files: files}
	data, sig, err := selfupdate.Sign(priv, m)
	if err != nil {
		return err
	}
	if _, err := selfupdate.Verify(data, sig, pub, o.repository); err != nil {
		return err
	}
	if err := os.MkdirAll(o.out, 0o755); err != nil {
		return err
	}
	for file, body := range map[string][]byte{name: pkg.Bytes(), selfupdate.ManifestAsset: data, selfupdate.SignatureAsset: sig} {
		if err := os.WriteFile(filepath.Join(o.out, file), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func verifyRelease(o options) error {
	pub, err := selfupdate.ParsePublicKey(o.publicKey)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(o.out, selfupdate.ManifestAsset))
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(filepath.Join(o.out, selfupdate.SignatureAsset))
	if err != nil {
		return err
	}
	m, err := selfupdate.Verify(data, sig, pub, o.repository)
	if err != nil {
		return err
	}
	notes, err := os.ReadFile(o.notes)
	if err != nil {
		return err
	}
	if m.Version != o.version || m.Package.Name != "oddward-"+o.version+"-app.zip" || m.Notes != string(bytes.TrimSpace(notes)) {
		return errors.New("signed version, package name or summary differs from release inputs")
	}
	if err := selfupdate.VerifyPackage(context.Background(), filepath.Join(o.out, m.Package.Name), m); err != nil {
		return err
	}
	rich, err := os.ReadFile(filepath.Join(o.out, selfupdate.ReleaseNotesAsset))
	if err != nil {
		return err
	}
	for _, file := range m.Files {
		if file.Path == selfupdate.ReleaseNotesAsset && file.SHA256 == sha(rich) {
			fmt.Printf("Verified signed release %s (%d files)\n", m.Version, len(m.Files))
			return nil
		}
	}
	return errors.New("release notes differ from signed package")
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
