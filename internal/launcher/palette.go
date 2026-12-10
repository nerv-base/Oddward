// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/style"
)

// srgbLinearLUT precomputes the exact WCAG 2.x sRGB-to-linear transfer curve
// for all 256 uint8 channel levels, avoiding repeated math.Pow(..., 2.4) calls.
var srgbLinearLUT = func() [256]float64 {
	var lut [256]float64
	for i := range lut {
		f := float64(i) / 255
		if f <= .04045 {
			lut[i] = f / 12.92
		} else {
			lut[i] = math.Pow((f+.055)/1.055, 2.4)
		}
	}
	return lut
}()

// defaultAccent is the launch tone when no key art is loaded or the art has no
// usable hue: a warm radiant amber-gold that reads crisply on dark glass.
var defaultAccent = style.Hex("#FFD84D")

// ArtAccent borrows the dominant vivid hue of a version's key art and tunes it
// into a jewel-saturated launch tone. Warm/bright hues pair with ink text at
// high contrast; deep blue/indigo/violet hues stay vibrant and saturated instead
// of bleaching into chalky pastel, pairing cleanly with crisp white text via
// accentForeground.
func ArtAccent(img image.Image) (style.Color, bool) {
	b := img.Bounds()
	if b.Empty() {
		return style.Color{}, false
	}
	const bins = 36
	var weight [bins]float64
	var sumX, sumY [bins]float64
	var sumS [bins]float64
	samples := 0
	stepX, stepY := max(b.Dx()/96, 1), max(b.Dy()/54, 1)
	accumulate := func(r, g, bl float64) {
		h, s, v := hsv(r, g, bl)
		if s < .28 || v < .2 {
			return
		}
		w := s * s * v
		i := int(h/10) % bins
		weight[i] += w
		sin, cos := math.Sincos(h * math.Pi / 180)
		sumX[i] += w * cos
		sumY[i] += w * sin
		sumS[i] += w * s
	}
	const inv255 = 1.0 / 255.0
	const inv65535 = 1.0 / 65535.0
	switch src := img.(type) {
	case *image.RGBA:
		for y := b.Min.Y; y < b.Max.Y; y += stepY {
			rowOff := (y - src.Rect.Min.Y) * src.Stride
			for x := b.Min.X; x < b.Max.X; x += stepX {
				samples++
				off := rowOff + (x-src.Rect.Min.X)*4
				a := src.Pix[off+3]
				if a < 0x80 {
					continue
				}
				accumulate(float64(src.Pix[off])*inv255, float64(src.Pix[off+1])*inv255, float64(src.Pix[off+2])*inv255)
			}
		}
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y += stepY {
			rowOff := (y - src.Rect.Min.Y) * src.Stride
			for x := b.Min.X; x < b.Max.X; x += stepX {
				samples++
				off := rowOff + (x-src.Rect.Min.X)*4
				a := src.Pix[off+3]
				if a < 0x80 {
					continue
				}
				// Match color.NRGBA.RGBA() premultiplied channel scaling.
				scale := (float64(a) / 255.0) * inv255
				accumulate(float64(src.Pix[off])*scale, float64(src.Pix[off+1])*scale, float64(src.Pix[off+2])*scale)
			}
		}
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y += stepY {
			for x := b.Min.X; x < b.Max.X; x += stepX {
				samples++
				yi := src.YOffset(x, y)
				ci := src.COffset(x, y)
				rr, gg, bb := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				accumulate(float64(rr)*inv255, float64(gg)*inv255, float64(bb)*inv255)
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y += stepY {
			for x := b.Min.X; x < b.Max.X; x += stepX {
				samples++
				r, g, bl, a := img.At(x, y).RGBA()
				if a < 0x8000 {
					continue
				}
				accumulate(float64(r)*inv65535, float64(g)*inv65535, float64(bl)*inv65535)
			}
		}
	}
	best, bestScore, total := -1, 0., 0.
	for i := range weight {
		total += weight[i]
		score := weight[i] + .5*(weight[(i+bins-1)%bins]+weight[(i+1)%bins])
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	// A few stray vivid pixels are noise, not a palette.
	if best < 0 || total < .02*float64(samples) {
		return style.Color{}, false
	}
	var x, y, ws, wt float64
	for _, i := range []int{(best + bins - 1) % bins, best, (best + 1) % bins} {
		x, y, ws, wt = x+sumX[i], y+sumY[i], ws+sumS[i], wt+weight[i]
	}
	hue := math.Atan2(y, x) * 180 / math.Pi
	if hue < 0 {
		hue += 360
	}
	sat := min(max(ws/wt, .78), .95)
	// Deep blue / indigo / violet hues have low perceptual luminance; forcing
	// 7:1 against ink pushes them past L=0.78 into dusty pastel. Keep them in
	// their luminous jewel range where pure white foreground reads crisply.
	if hue >= 215 && hue <= 282 {
		for l := .56; l >= .46; l -= .01 {
			c := hslColor(hue, sat, l)
			if contrastRatio(c, pureWhite) >= 4.6 {
				return c, true
			}
		}
		return hslColor(hue, sat, .54), true
	}
	for l := .62; ; l += .02 {
		c := hslColor(hue, sat, l)
		if contrastRatio(c, ink) >= 7 || l >= .80 {
			return c, true
		}
	}
}

// accentForeground selects crisp dark ink or pure white over an accent fill,
// choosing whichever delivers higher perceptual contrast.
func accentForeground(bg style.Color) style.Color {
	if contrastRatio(bg, ink) >= contrastRatio(bg, pureWhite) {
		return ink
	}
	return pureWhite
}

// accentReadable lifts dark-luminance accents (such as electric cobalt/indigo)
// gently when used as foreground text or small icons over dark glass so links
// and status numbers always meet comfortable contrast.
func accentReadable(c style.Color) style.Color {
	darkGlass := style.Hex("#141722")
	if contrastRatio(c, darkGlass) >= 5.2 {
		return c
	}
	for t := float32(.12); t <= .60; t += .06 {
		lifted := c.Mix(pureWhite, t)
		if contrastRatio(lifted, darkGlass) >= 5.2 {
			return lifted
		}
	}
	return c.Mix(pureWhite, .48)
}

// accentCompanion shifts the art-derived accent along the hue wheel to create a
// harmonious prismatic split color for optical rim dispersion and ambient
// sub-page caustics without hardcoding any single game version's palette.
func accentCompanion(c style.Color) style.Color {
	h, s, v := hsv(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	if s < .15 || v < .15 {
		return style.Hex("#7CE8FF")
	}
	shifted := math.Mod(h+46, 360)
	return hslColor(shifted, min(max(s, .76), .94), .68)
}

// PosterAccent reads the same still LoadPoster would show, without caching or
// copying it, and derives its launch tone.
func PosterAccent(videoPath, posterPath string) (style.Color, bool) {
	if posterPath == "" && videoPath != "" {
		posterPath = filepath.Join(filepath.Dir(videoPath), "bg_0.png")
	}
	if posterPath == "" {
		return style.Color{}, false
	}
	f, err := os.Open(posterPath)
	if err != nil {
		return style.Color{}, false
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return style.Color{}, false
	}
	return ArtAccent(img)
}

func hsv(r, g, b float64) (h, s, v float64) {
	hi, lo := max(r, g, b), min(r, g, b)
	v, d := hi, hi-lo
	if hi == 0 || d == 0 {
		return 0, 0, v
	}
	s = d / hi
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hslColor(h, s, l float64) style.Color {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	to := func(v float64) uint8 { return uint8(math.Round(min(max(v+m, 0), 1) * 255)) }
	return style.RGBA(to(r), to(g), to(b), 1)
}

func luminance(c style.Color) float64 {
	return .2126*srgbLinearLUT[c.R] + .7152*srgbLinearLUT[c.G] + .0722*srgbLinearLUT[c.B]
}

func contrastRatio(a, b style.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}
