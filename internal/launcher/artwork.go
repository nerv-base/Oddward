// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LoadPosterAndAccent decodes the explicitly supplied poster (or the video's
// bg_0.png sibling) once and derives both its UI bitmap and accent color.
func LoadPosterAndAccent(videoPath, posterPath string) (*ui.Bitmap, s.Color, bool, error) {
	if posterPath == "" && videoPath != "" {
		posterPath = filepath.Join(filepath.Dir(videoPath), "bg_0.png")
	}
	if posterPath == "" {
		return nil, s.Color{}, false, nil
	}
	data, err := os.ReadFile(posterPath)
	if err != nil {
		return nil, s.Color{}, false, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, s.Color{}, false, err
	}
	tone, ok := ArtAccent(img)
	return ui.NewBitmap(img), tone, ok, nil
}

// LoadPoster uses only the explicitly supplied image or the video's bg_0.png
// sibling. It never scans an installation, generates thumbnails or writes files.
func LoadPoster(videoPath, posterPath string) (*ui.Bitmap, error) {
	if posterPath == "" && videoPath != "" {
		posterPath = filepath.Join(filepath.Dir(videoPath), "bg_0.png")
	}
	return LoadArtwork(posterPath)
}

// LoadArtwork reads explicitly configured local artwork; it never fetches or copies it.
func LoadArtwork(path string) (*ui.Bitmap, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmap(data)
}
