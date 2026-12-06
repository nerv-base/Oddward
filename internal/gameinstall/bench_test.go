// SPDX-License-Identifier: GPL-3.0-or-later
package gameinstall

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/database/dbtest"
)

func benchWriteFile(b *testing.B, path string, data []byte) {
	b.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkTxnCommit_100Files(b *testing.B) {
	const n = 100
	b.ReportAllocs()
	for iter := 0; iter < b.N; iter++ {
		b.StopTimer()
		root := filepath.Join(b.TempDir(), "game")
		if err := os.MkdirAll(root, 0700); err != nil {
			b.Fatal(err)
		}
		pe := make([]byte, 90)
		copy(pe, "MZ")
		binary.LittleEndian.PutUint32(pe[60:64], 64)
		copy(pe[64:68], "PE\x00\x00")
		binary.LittleEndian.PutUint16(pe[68:70], 0x8664)
		binary.LittleEndian.PutUint16(pe[84:86], 2)
		binary.LittleEndian.PutUint16(pe[86:88], 2)
		binary.LittleEndian.PutUint16(pe[88:90], 0x20b)
		benchWriteFile(b, filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/HT/Binaries/Win64/HTGame.exe")), pe)
		benchWriteFile(b, filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/PatcherConfig/Patch_Windows.json")), []byte(`{"appId":"1289","branchName":"PC_150"}`))
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/HT/Content/Paks")), 0700); err != nil {
			b.Fatal(err)
		}
		db := dbtest.Open(b)
		s, err := NewStore(db, b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		key, err := InstallKey(root)
		if err != nil {
			b.Fatal(err)
		}
		work := filepath.Join(root, ".oddward")
		oldTargets := make([]InstallTarget, 0, n)
		newTargets := make([]InstallTarget, 0, n)
		txnFiles := make([]TxnFile, 0, n)
		for i := 0; i < n; i++ {
			rel := fmt.Sprintf("Client/WindowsNoEditor/Sub%02d/file_%04d.bin", i%10, i)
			oldData := []byte(fmt.Sprintf("old-payload-%04d", i))
			newData := []byte(fmt.Sprintf("new-payload-%04d-updated", i))
			benchWriteFile(b, filepath.Join(root, filepath.FromSlash(rel)), oldData)
			blobRel := fmt.Sprintf("cache/blobs/b%04d", i)
			benchWriteFile(b, filepath.Join(work, filepath.FromSlash(blobRel)), newData)
			oldMD5 := fmt.Sprintf("%x", md5.Sum(oldData))
			newMD5 := fmt.Sprintf("%x", md5.Sum(newData))
			oldTargets = append(oldTargets, InstallTarget{Path: rel, MD5: oldMD5, Size: int64(len(oldData))})
			newTargets = append(newTargets, InstallTarget{Path: rel, MD5: newMD5, Size: int64(len(newData))})
			txnFiles = append(txnFiles, TxnFile{Path: rel, MD5: newMD5, Size: int64(len(newData)), Source: blobRel, Origin: "full"})
		}
		oldRec := InstallRecord{
			Schema: 2, Root: root, InstallKey: key, Mode: "adopted", State: "ready",
			Branch: "PC_150", Version: "1.0",
			ListHash: fmt.Sprintf("%x", md5.Sum([]byte("old"))), ManifestDigest: fmt.Sprintf("%x", md5.Sum([]byte("old"))),
			TxnID: "old-txn", VerifyCoverage: "metadata", CreatedAt: time.Now().UTC(),
			Targets: oldTargets,
		}
		if err := s.writeInstall(context.Background(), oldRec); err != nil {
			b.Fatal(err)
		}
		cand := oldRec
		cand.Version = "1.1"
		cand.ListHash = fmt.Sprintf("%x", md5.Sum([]byte("new")))
		cand.ManifestDigest = cand.ListHash
		cand.Targets = newTargets
		in := TxnInput{
			Root: root, WorkRoot: work, TxnID: "bench-txn", Candidate: cand, Files: txnFiles,
			Guard:             func(context.Context) error { return nil },
			FreeBytes:         func(context.Context) (int64, error) { return 1 << 30, nil },
			RequiredFreeBytes: 100, BackupRetention: 0, AllowMetadataBaseline: true,
		}
		b.StartTimer()
		if _, err := s.Commit(context.Background(), in); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerifyInstallation_100Files(b *testing.B) {
	const n = 100
	b.ReportAllocs()
	for iter := 0; iter < b.N; iter++ {
		b.StopTimer()
		root := filepath.Join(b.TempDir(), "game")
		if err := os.MkdirAll(root, 0700); err != nil {
			b.Fatal(err)
		}
		pe := make([]byte, 90)
		copy(pe, "MZ")
		binary.LittleEndian.PutUint32(pe[60:64], 64)
		copy(pe[64:68], "PE\x00\x00")
		binary.LittleEndian.PutUint16(pe[68:70], 0x8664)
		binary.LittleEndian.PutUint16(pe[84:86], 2)
		binary.LittleEndian.PutUint16(pe[86:88], 2)
		binary.LittleEndian.PutUint16(pe[88:90], 0x20b)
		benchWriteFile(b, filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/HT/Binaries/Win64/HTGame.exe")), pe)
		benchWriteFile(b, filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/PatcherConfig/Patch_Windows.json")), []byte(`{"appId":"1289","branchName":"PC_150"}`))
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash("Client/WindowsNoEditor/HT/Content/Paks")), 0700); err != nil {
			b.Fatal(err)
		}
		db := dbtest.Open(b)
		s, err := NewStore(db, b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		key, err := InstallKey(root)
		if err != nil {
			b.Fatal(err)
		}
		targets := make([]InstallTarget, 0, n)
		for i := 0; i < n; i++ {
			rel := fmt.Sprintf("Client/WindowsNoEditor/Sub%02d/file_%04d.bin", i%10, i)
			data := make([]byte, 4096)
			for j := range data {
				data[j] = byte((i + j) & 0xff)
			}
			benchWriteFile(b, filepath.Join(root, filepath.FromSlash(rel)), data)
			targets = append(targets, InstallTarget{Path: rel, MD5: fmt.Sprintf("%x", md5.Sum(data)), Size: int64(len(data))})
		}
		rec := InstallRecord{
			Schema: 2, Root: root, InstallKey: key, Mode: "adopted", State: "ready",
			Branch: "PC_150", Version: "1.0",
			ListHash: fmt.Sprintf("%x", md5.Sum([]byte("v1"))), ManifestDigest: fmt.Sprintf("%x", md5.Sum([]byte("v1"))),
			TxnID: "t1", VerifyCoverage: "metadata", CreatedAt: time.Now().UTC(),
			Targets: targets,
		}
		if err := s.writeInstall(context.Background(), rec); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		res, err := s.VerifyInstallation(context.Background(), root, nil)
		if err != nil || res.Verified != n {
			b.Fatalf("VerifyInstallation: verified=%d err=%v", res.Verified, err)
		}
	}
}
