// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"image"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/nerv-base/Oddward/internal/brandingcache"
	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/news"
)

func brandingAdapterPNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for i := range picture.Pix {
		picture.Pix[i] = shade
	}
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func brandingAdapterRecord(t *testing.T, imageBytes []byte) launcher.BrandingRecord {
	t.Helper()
	sum := md5.Sum(imageBytes)
	return launcher.BrandingRecord{
		Image: imageBytes,
		Slogan: news.Slogan{
			CoverCode: "cover123456",
			URL:       "https://yh.wanmei.com/images/cover123456/slogan.png",
			ETag:      `"v1"`,
			MD5:       hex.EncodeToString(sum[:]),
			Bytes:     len(imageBytes),
			Width:     4,
			Height:    3,
		},
		VersionName: news.VersionName{
			Number:     "1.2",
			Name:       "星海回响",
			ArticleURL: "https://yh.wanmei.com/news/gamebroad/20261119/slogan.html",
		},
	}
}

func TestBrandingCacheAdapterLoadsLogoWithoutSlogan(t *testing.T) {
	db := dbtest.Open(t)
	cache, err := brandingcache.Open(db, filepath.Join(t.TempDir(), "branding"))
	if err != nil {
		t.Fatal(err)
	}
	logo := brandingAdapterPNG(t, 0x44)
	if err := cache.SaveLogo(context.Background(), logo); err != nil {
		t.Fatal(err)
	}
	got, err := (brandingCacheAdapter{cache: cache}).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Logo, logo) {
		t.Fatal("the adapter did not return the independently cached logo")
	}
}

func TestBrandingCacheAdapterSavePersistsLogoWithoutSlogan(t *testing.T) {
	db := dbtest.Open(t)
	cache, err := brandingcache.Open(db, filepath.Join(t.TempDir(), "branding"))
	if err != nil {
		t.Fatal(err)
	}
	adapter := brandingCacheAdapter{cache: cache}
	logo := brandingAdapterPNG(t, 0x55)
	if err := adapter.Save(context.Background(), launcher.BrandingRecord{Logo: logo}); err != nil {
		t.Fatal(err)
	}
	got, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Logo, logo) {
		t.Fatal("the adapter did not persist the logo")
	}
}

func TestBrandingCacheAdapterKeepsSloganWhenLogoIsMissing(t *testing.T) {
	db := dbtest.Open(t)
	cache, err := brandingcache.Open(db, filepath.Join(t.TempDir(), "branding"))
	if err != nil {
		t.Fatal(err)
	}
	adapter := brandingCacheAdapter{cache: cache}
	imageBytes := brandingAdapterPNG(t, 0x66)
	record := brandingAdapterRecord(t, imageBytes)
	if err := adapter.Save(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	got, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Image, imageBytes) {
		t.Fatal("a missing optional logo must not hide the cached slogan")
	}
}
