// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// galleryCanvasState owns the 2D seamless editorial-quilt infinite gallery wall
// camera, cached multi-scale layout, inertia physics and pointer drag gesture
// state strictly on the UI thread.
type galleryCanvasState struct {
	camX, camY float32 // world-space center currently at viewport center
	zoom       float32 // 1.0 = default exhibition scale
	velX, velY float32 // world-space velocity in px/sec for damped inertia
	lastTick   time.Time

	dragging     bool
	dragMoved    bool
	dragOnHeart  bool
	dragAssetID  int64
	dragStartX   float32
	dragStartY   float32
	dragLastX    float32
	dragLastY    float32
	dragLastTime time.Time
	hoveredID    int64

	quilt      galleryQuilt
	quiltRev   uint64
	quiltCount int
	cameraRev  uint64
}

func (st *galleryCanvasState) ensureInit() {
	if st.zoom <= 0 {
		st.zoom = 1
	}
}

func (st *galleryCanvasState) reset() {
	st.camX, st.camY = 0, 0
	st.zoom = 1
	st.velX, st.velY = 0, 0
	st.dragging = false
	st.dragMoved = false
	st.dragOnHeart = false
	st.dragAssetID = 0
}

func (st *galleryCanvasState) ensureQuilt(assets []GalleryAsset, rev uint64) galleryQuilt {
	if st.quiltRev != rev || st.quiltCount != len(assets) {
		st.quilt = computeGalleryQuilt(assets)
		st.quiltRev = rev
		st.quiltCount = len(assets)
	}
	return st.quilt
}

func (st *galleryCanvasState) recenter(q galleryQuilt, viewW, viewH float32) {
	st.reset()
	minX, maxX, minY, _ := q.cameraBounds(viewW, viewH, st.zoom)
	st.camX = clampFloat32(0, minX, maxX)
	st.camY = minY
}

// galleryQuiltTile places one asset onto an integer span of the atomic 16:9
// grid so uniform 16:9 game captures form a multi-scale editorial mosaic
// (3x3 hero, 2x2 feature, 1x2 native portrait, 1x1 compact) with zero gaps,
// zero rounded corners and zero interior holes.
type galleryQuiltTile struct {
	assetIdx int
	col, row int
	spanW    int
	spanH    int
}

type galleryQuilt struct {
	cols       int
	rows       int
	originX    float32 // world X of cell (0,0) top-left so wall centers at (0,0)
	originY    float32 // world Y of cell (0,0) top-left so wall centers at (0,0)
	worldW     float32
	worldH     float32
	tiles      []galleryQuiltTile
	rowBuckets [][]int // starting row -> indices into tiles for O(visible) rendering
}

func (q galleryQuilt) tileWorldRect(t galleryQuiltTile) ui.Rect {
	return ui.Rect{
		X: q.originX + float32(t.col)*galleryCanvasUnitW,
		Y: q.originY + float32(t.row)*galleryCanvasUnitH,
		W: float32(t.spanW) * galleryCanvasUnitW,
		H: float32(t.spanH) * galleryCanvasUnitH,
	}
}

func galleryAssetIsPortrait(a GalleryAsset) bool {
	return a.Width > 0 && a.Height > 0 && a.Height*10 > a.Width*11
}

// galleryAssetHash mixes SHA256 or ID into a deterministic unsigned value so
// editorial rhythm stays stable across pans and reloads without randomness.
func galleryAssetHash(a GalleryAsset, idx int) uint32 {
	var h uint32 = 2166136261
	if a.SHA256 != "" {
		limit := min(len(a.SHA256), 16)
		for i := 0; i < limit; i++ {
			h ^= uint32(a.SHA256[i])
			h *= 16777619
		}
		return h
	}
	v := uint64(a.ID)*2654435761 ^ uint64(idx+1)*40503
	return uint32(v ^ (v >> 32))
}

// galleryAssetPriority scores real user/media curation signals so favorites,
// videos, full-res exports, tagged/albumed and archived works naturally rise
// to hero/feature scale while uncurated libraries still receive editorial rhythm.
func galleryAssetPriority(a GalleryAsset) int {
	score := 0
	if a.Favorited {
		score += 4
	}
	if a.IsVideo() {
		score += 3
	}
	if a.HasExported {
		score += 2
	}
	if len(a.Tags) > 0 || len(a.AlbumIDs) > 0 {
		score += 2
	}
	if a.HasArchived {
		score++
	}
	if a.Width >= 2560 {
		score++
	}
	return score
}

// computeGalleryQuilt packs assets into a zero-hole flush multi-scale quilt.
// All landscape tiers (3x3, 2x2, 1x1) share exact 16:9 geometry so game photos
// keep their full frame uncropped; true portrait captures claim 1x2 slots.
func computeGalleryQuilt(assets []GalleryAsset) galleryQuilt {
	n := len(assets)
	if n == 0 {
		return galleryQuilt{}
	}

	// Curated small-library compositions (1..6 works): exact zero-hole blocks
	// with natural scale hierarchy even before a library grows large.
	if n <= 6 {
		return buildSmallGalleryQuilt(assets)
	}

	// Assign target spans with rolling cadence so scale contrast holds even
	// inside uniform tabs (e.g. all Favorites or all Videos or all raw 16:9).
	type pendingItem struct {
		idx   int
		wantW int
		wantH int
		prio  int
	}
	allowHero := n >= 9
	queue := make([]pendingItem, n)
	totalCells := 0
	sinceHero := 99
	consecFeature := 0
	for i, a := range assets {
		prio := galleryAssetPriority(a)
		h := galleryAssetHash(a, i)
		var w, ht int
		switch {
		case galleryAssetIsPortrait(a):
			w, ht = 1, 2
			consecFeature = 0
		case i == 0 && allowHero:
			// Lead latest work anchors the top-left of the wall as a 3x3 showcase hero.
			w, ht = 3, 3
			sinceHero = 0
			consecFeature = 0
		case allowHero && sinceHero >= 8 && (prio >= 4 || (prio >= 2 && h%3 == 0) || sinceHero >= 11):
			w, ht = 3, 3
			sinceHero = 0
			consecFeature = 0
		case consecFeature < 2 && (prio >= 3 || (prio >= 1 && h%3 != 0) || h%4 == 0):
			w, ht = 2, 2
			sinceHero++
			consecFeature++
		default:
			w, ht = 1, 1
			sinceHero++
			consecFeature = 0
		}
		queue[i] = pendingItem{idx: i, wantW: w, wantH: ht, prio: prio}
		totalCells += w * ht
	}

	// Each atomic cell is already 16:9 (192x108), so cols ≈ sqrt(totalCells)
	// naturally yields a balanced ~16:9 physical 2D wall at every library size.
	gridCols := int(math.Round(math.Sqrt(float64(totalCells))))
	if allowHero && gridCols < 7 {
		gridCols = 7
	} else if gridCols < 5 {
		gridCols = 5
	}

	// Zero-hole skyline packer: always fills the lexicographically earliest
	// skyline trough (minRow, leftmost col), using a short lookahead window
	// (<= 6 items) to plug narrow troughs with 1x1/1x2 works rather than
	// shrinking upcoming heroes unnecessarily.
	colHeight := make([]int, gridCols)
	tiles := make([]galleryQuiltTile, 0, n)
	maxRow := 0

	const lookahead = 6
	head := 0
	for head < len(queue) {
		minR := colHeight[0]
		startC := 0
		for c := 1; c < gridCols; c++ {
			if colHeight[c] < minR {
				minR = colHeight[c]
				startC = c
			}
		}
		runW := 1
		for startC+runW < gridCols && colHeight[startC+runW] == minR {
			runW++
		}

		// Pick the first item within the local window whose desired width fits runW.
		rem := len(queue) - head
		pick := -1
		win := min(rem, lookahead)
		for k := 0; k < win; k++ {
			if queue[head+k].wantW <= runW {
				pick = k
				break
			}
		}
		if pick < 0 {
			pick = 0
		}
		item := queue[head+pick]
		// O(1) local shift of at most lookahead-1 elements instead of O(N) tail shift.
		if pick > 0 {
			copy(queue[head+1:head+pick+1], queue[head:head+pick])
		}
		head++
		left := len(queue) - head

		w, h := item.wantW, item.wantH
		// Gracefully shrink if no local lookahead item fit a narrow trough.
		if w > runW {
			if runW >= 2 {
				w, h = 2, 2
			} else if galleryAssetIsPortrait(assets[item.idx]) {
				w, h = 1, 2
			} else {
				w, h = 1, 1
			}
		}

		// Level off the final band so the bottom silhouette stays composed.
		if left == 0 && w == 1 && runW >= 2 {
			skyMax := minR
			for _, ch := range colHeight {
				if ch > skyMax {
					skyMax = ch
				}
			}
			if skyMax-minR >= 2 && !galleryAssetIsPortrait(assets[item.idx]) {
				w, h = 2, 2
			}
		} else if left < gridCols/2 && w == 3 && h == 3 {
			w, h = 2, 2
		}

		tiles = append(tiles, galleryQuiltTile{
			assetIdx: item.idx,
			col:      startC,
			row:      minR,
			spanW:    w,
			spanH:    h,
		})
		for k := 0; k < w; k++ {
			colHeight[startC+k] = minR + h
		}
		if minR+h > maxRow {
			maxRow = minR + h
		}
	}

	return finalizeGalleryQuilt(gridCols, maxRow, tiles)
}

func buildSmallGalleryQuilt(assets []GalleryAsset) galleryQuilt {
	n := len(assets)
	var cols, rows int
	var tiles []galleryQuiltTile
	switch n {
	case 1:
		cols, rows = 3, 3
		tiles = []galleryQuiltTile{{assetIdx: 0, col: 0, row: 0, spanW: 3, spanH: 3}}
	case 2:
		cols, rows = 4, 2
		tiles = []galleryQuiltTile{
			{assetIdx: 0, col: 0, row: 0, spanW: 2, spanH: 2},
			{assetIdx: 1, col: 2, row: 0, spanW: 2, spanH: 2},
		}
	case 3:
		cols, rows = 3, 2
		tiles = []galleryQuiltTile{
			{assetIdx: 0, col: 0, row: 0, spanW: 2, spanH: 2},
			{assetIdx: 1, col: 2, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 2, col: 2, row: 1, spanW: 1, spanH: 1},
		}
	case 4:
		cols, rows = 4, 2
		tiles = []galleryQuiltTile{
			{assetIdx: 0, col: 0, row: 0, spanW: 2, spanH: 2},
			{assetIdx: 1, col: 2, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 2, col: 2, row: 1, spanW: 1, spanH: 1},
			{assetIdx: 3, col: 3, row: 0, spanW: 1, spanH: 2},
		}
	case 5:
		cols, rows = 4, 2
		tiles = []galleryQuiltTile{
			{assetIdx: 0, col: 0, row: 0, spanW: 2, spanH: 2},
			{assetIdx: 1, col: 2, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 2, col: 3, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 3, col: 2, row: 1, spanW: 1, spanH: 1},
			{assetIdx: 4, col: 3, row: 1, spanW: 1, spanH: 1},
		}
	case 6:
		cols, rows = 4, 3
		tiles = []galleryQuiltTile{
			{assetIdx: 0, col: 0, row: 0, spanW: 2, spanH: 2},
			{assetIdx: 1, col: 2, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 2, col: 3, row: 0, spanW: 1, spanH: 1},
			{assetIdx: 3, col: 2, row: 1, spanW: 2, spanH: 2},
			{assetIdx: 4, col: 0, row: 2, spanW: 1, spanH: 1},
			{assetIdx: 5, col: 1, row: 2, spanW: 1, spanH: 1},
		}
	}
	return finalizeGalleryQuilt(cols, rows, tiles)
}

func finalizeGalleryQuilt(cols, rows int, tiles []galleryQuiltTile) galleryQuilt {
	worldW := float32(cols) * galleryCanvasUnitW
	worldH := float32(rows) * galleryCanvasUnitH
	buckets := make([][]int, rows)
	for i, t := range tiles {
		if t.row >= 0 && t.row < rows {
			buckets[t.row] = append(buckets[t.row], i)
		}
	}
	for r := range buckets {
		b := buckets[r]
		if len(b) > 1 {
			sort.Slice(b, func(i, j int) bool {
				return tiles[b[i]].col < tiles[b[j]].col
			})
		}
	}
	return galleryQuilt{
		cols:       cols,
		rows:       rows,
		originX:    -worldW / 2,
		originY:    -worldH / 2,
		worldW:     worldW,
		worldH:     worldH,
		tiles:      tiles,
		rowBuckets: buckets,
	}
}

// cameraBounds returns the soft finite camera limits so few photos stay
// balanced in frame without duplication, while large libraries roam smoothly
// across all tiles edge-to-edge under the floating header HUD.
func (q galleryQuilt) cameraBounds(viewW, viewH, zoom float32) (minX, maxX, minY, maxY float32) {
	if zoom <= 0 {
		zoom = 1
	}
	hudTop := float32(148)
	hudBottom := float32(64)

	visW := max(viewW, 160) / zoom
	visH := max(viewH-hudTop-hudBottom, 160) / zoom
	hudCenterOffsetY := (hudTop - hudBottom) / (2 * zoom)

	if q.worldW <= visW {
		minX, maxX = 0, 0
	} else {
		halfSpanX := (q.worldW - visW) / 2
		minX, maxX = -halfSpanX, halfSpanX
	}
	if q.worldH <= visH {
		minY, maxY = -hudCenterOffsetY, -hudCenterOffsetY
	} else {
		halfSpanY := (q.worldH - visH) / 2
		minY = -halfSpanY - hudCenterOffsetY
		maxY = halfSpanY - hudCenterOffsetY
	}
	return minX, maxX, minY, maxY
}

func (s *Shell) stepGalleryCanvasPhysics(now time.Time, q galleryQuilt, viewW, viewH float32) bool {
	st := &s.gallery.canvas
	st.ensureInit()
	dt := float32(0.016)
	if !st.lastTick.IsZero() {
		raw := float32(now.Sub(st.lastTick).Seconds())
		if raw > 0 && raw < 0.1 {
			dt = raw
		}
	}
	st.lastTick = now

	minX, maxX, minY, maxY := q.cameraBounds(viewW, viewH, st.zoom)

	// Under reduced motion, clamp immediately without inertia or spring-back.
	if !s.motion() {
		st.velX, st.velY = 0, 0
		if !st.dragging {
			st.camX = clampFloat32(st.camX, minX, maxX)
			st.camY = clampFloat32(st.camY, minY, maxY)
		}
		return false
	}

	if st.dragging {
		return false
	}

	// Integrate damped inertia velocity.
	moving := false
	if math.Abs(float64(st.velX)) > 6 || math.Abs(float64(st.velY)) > 6 {
		st.camX += st.velX * dt
		st.camY += st.velY * dt
		decay := float32(math.Exp(float64(-dt * 7.2)))
		st.velX *= decay
		st.velY *= decay
		moving = true
	} else {
		st.velX, st.velY = 0, 0
	}

	// Soft elastic spring-back when past finite gallery bounds.
	targetX := clampFloat32(st.camX, minX, maxX)
	targetY := clampFloat32(st.camY, minY, maxY)
	dx := targetX - st.camX
	dy := targetY - st.camY
	if math.Abs(float64(dx)) > 0.6 || math.Abs(float64(dy)) > 0.6 {
		pull := 1 - float32(math.Exp(float64(-dt*12.0)))
		st.camX += dx * pull
		st.camY += dy * pull
		st.velX *= 0.72
		st.velY *= 0.72
		moving = true
	} else {
		st.camX, st.camY = targetX, targetY
	}
	return moving
}

func (s *Shell) adjustGalleryCanvasZoom(q galleryQuilt, viewW, viewH, factor, anchorX, anchorY float32) {
	st := &s.gallery.canvas
	st.ensureInit()
	oldZoom := st.zoom
	nextZoom := clampFloat32(oldZoom*factor, galleryCanvasZoomMin, galleryCanvasZoomMax)
	if nextZoom == oldZoom {
		return
	}
	worldX := st.camX + (anchorX-viewW/2)/oldZoom
	worldY := st.camY + (anchorY-viewH/2)/oldZoom
	st.zoom = nextZoom
	st.camX = worldX - (anchorX-viewW/2)/nextZoom
	st.camY = worldY - (anchorY-viewH/2)/nextZoom
	st.velX, st.velY = 0, 0
	minX, maxX, minY, maxY := q.cameraBounds(viewW, viewH, st.zoom)
	st.camX = clampFloat32(st.camX, minX, maxX)
	st.camY = clampFloat32(st.camY, minY, maxY)
}

// galleryCanvasTileThumbEdge picks a quantized thumbnail tier proportional to
// the tile's rendered physical pixel size so 3x3 heroes decode crisply while
// 1x1 compact tiles stay lightweight.
func galleryCanvasTileThumbEdge(sw, sh, dpiScale float32) int {
	phys := max(sw, sh) * max(dpiScale, 1)
	switch {
	case phys > 560:
		return 768
	case phys > 360:
		return 512
	default:
		return galleryThumbEdgeL1
	}
}

func galleryCanvasHeartRect(sw, sh float32) (rect ui.Rect, inset, iconSize float32) {
	_ = sh
	heartSize := float32(28)
	inset = 8
	iconSize = 13
	if sw < 240 {
		heartSize = 22
		inset = 6
		iconSize = 11
	}
	return ui.Rect{X: sw - heartSize - inset, Y: inset, W: heartSize, H: heartSize}, inset, iconSize
}

func (s *Shell) galleryCanvasViewport(c *ui.Context) (float32, float32) {
	sz := ui.Untrack(c.Size().Get)
	return max(sz.Width, 480), max(sz.Height, 360)
}

func (s *Shell) galleryCanvasHitTile(q galleryQuilt, viewW, viewH, cx, cy float32) (asset GalleryAsset, onHeart bool, ok bool) {
	st := &s.gallery.canvas
	assets := s.gallery.assets
	if len(assets) == 0 || st.zoom <= 0 || q.rows == 0 {
		return GalleryAsset{}, false, false
	}
	worldY := st.camY + (cy-viewH/2)/st.zoom
	row := int(math.Floor(float64((worldY - q.originY) / galleryCanvasUnitH)))
	rowStart := max(0, row-2)
	rowEnd := min(q.rows-1, row+1)
	for r := rowStart; r <= rowEnd; r++ {
		for _, ti := range q.rowBuckets[r] {
			qt := q.tiles[ti]
			if qt.assetIdx < 0 || qt.assetIdx >= len(assets) {
				continue
			}
			wr := q.tileWorldRect(qt)
			sx := float32(math.Round(float64(viewW/2 + (wr.X-st.camX)*st.zoom)))
			sy := float32(math.Round(float64(viewH/2 + (wr.Y-st.camY)*st.zoom)))
			sx1 := float32(math.Round(float64(viewW/2 + (wr.X+wr.W-st.camX)*st.zoom)))
			sy1 := float32(math.Round(float64(viewH/2 + (wr.Y+wr.H-st.camY)*st.zoom)))
			sw := max(sx1-sx, 1)
			sh := max(sy1-sy, 1)
			if cx >= sx && cx < sx+sw && cy >= sy && cy < sy+sh {
				a := assets[qt.assetIdx]
				heartRect, _, _ := galleryCanvasHeartRect(sw, sh)
				lx, ly := cx-sx, cy-sy
				hitHeart := !s.Model.Gallery.SelectMode && !a.Invalid &&
					heartRect.W > 0 && lx >= heartRect.X && lx <= heartRect.X+heartRect.W &&
					ly >= heartRect.Y && ly <= heartRect.Y+heartRect.H
				return a, hitHeart, true
			}
		}
	}
	return GalleryAsset{}, false, false
}

// galleryInfiniteCanvasMount renders the seamless sharp-cornered multi-scale
// infinite gallery wall with O(visible) row-bucket culling, rubber-band finite
// edges, left-drag inertia panning, wheel scroll & Ctrl+wheel zoom.
// The outer canvasEl stays stably mounted across camera updates so active
// pointer drags never lose capture.
func (s *Shell) galleryInfiniteCanvasMount(opaque bool) {
	c := ui.Current()
	sig := s.ensureSignals()
	st := &s.gallery.canvas
	st.ensureInit()

	draggingSig := ui.NewSignal(false)
	var canvasEl ui.Element

	loop := ui.OnFrame(func(f ui.Frame) bool {
		assets := s.gallery.assets
		if len(assets) == 0 || s.Model.Page != state.Gallery || s.Model.Gallery.ViewMode != state.GalleryViewCanvas || s.Model.Gallery.ViewerOpen {
			return false
		}
		viewW, viewH := s.galleryCanvasViewport(c)
		quilt := st.ensureQuilt(assets, s.gallery.rowsRev)
		moving := s.stepGalleryCanvasPhysics(f.Now, quilt, viewW, viewH)
		s.markDirty(dirtyGalleryCanvas)
		canvasEl.Repaint()
		return moving
	})
	loop.Stop()
	sig.canvasLoop = loop
	ui.OnCleanup(func() {
		loop.Stop()
		if sig.canvasLoop == loop {
			sig.canvasLoop = nil
		}
		st.dragging = false
		st.hoveredID = 0
	})

	startPhysics := func() {
		st.lastTick = c.Now()
		loop.Start()
	}

	canvasEl = ui.Box().Key("gallery-infinite-canvas").Style(
		style.Position(style.Absolute),
		style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
		style.Overflow(style.Clip),
		style.Cursor(func() style.CursorShape {
			if draggingSig.Get() {
				return style.CursorGrabbing
			}
			return style.CursorGrab
		}),
	).Label("无限画廊画布").AutoFocus()

	ui.Watch(sig.galleryCanvas.Get, func(_, _ uint64) {
		canvasEl.Repaint()
	})
	ui.Watch(sig.gallery.Get, func(_, _ uint64) {
		canvasEl.Repaint()
	})

	canvasEl.OnPinch(func(pn ui.Pinch) {
		if pn.Scale <= 0 || pn.Scale == 1 || len(s.gallery.assets) == 0 {
			return
		}
		viewW, viewH := s.galleryCanvasViewport(c)
		quilt := st.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
		s.adjustGalleryCanvasZoom(quilt, viewW, viewH, pn.Scale, pn.X, pn.Y)
		s.markDirty(dirtyGalleryCanvas | dirtyGallery)
		canvasEl.Repaint()
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if len(s.gallery.assets) == 0 {
			return false
		}
		viewW, viewH := s.galleryCanvasViewport(c)
		quilt := st.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
		if ev.Mods&ui.Ctrl != 0 {
			if ev.DY == 0 {
				return false
			}
			factor := float32(1.12)
			if ev.DY > 0 {
				factor = 1 / factor
			}
			s.adjustGalleryCanvasZoom(quilt, viewW, viewH, factor, ev.X, ev.Y)
			s.markDirty(dirtyGalleryCanvas | dirtyGallery)
			canvasEl.Repaint()
			return true
		}
		dx, dy := ev.DX, ev.DY
		if ev.Mods&ui.Shift != 0 && dx == 0 {
			dx, dy = dy, 0
		}
		if dx == 0 && dy == 0 {
			return false
		}
		st.velX, st.velY = 0, 0
		st.camX += dx / st.zoom
		st.camY += dy / st.zoom
		minX, maxX, minY, maxY := quilt.cameraBounds(viewW, viewH, st.zoom)
		pad := float32(48) / st.zoom
		if !s.motion() {
			pad = 0
		}
		st.camX = clampFloat32(st.camX, minX-pad, maxX+pad)
		st.camY = clampFloat32(st.camY, minY-pad, maxY+pad)
		s.markDirty(dirtyGalleryCanvas)
		canvasEl.Repaint()
		if s.motion() {
			startPhysics()
		}
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		if len(s.gallery.assets) == 0 {
			return
		}
		viewW, viewH := s.galleryCanvasViewport(c)
		quilt := st.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			loop.Stop()
			hitAsset, onHeart, hit := s.galleryCanvasHitTile(quilt, viewW, viewH, ev.X, ev.Y)
			st.dragging = true
			draggingSig.Set(true)
			st.dragMoved = false
			st.dragOnHeart = onHeart
			st.velX, st.velY = 0, 0
			st.dragStartX, st.dragStartY = ev.X, ev.Y
			st.dragLastX, st.dragLastY = ev.X, ev.Y
			st.dragLastTime = c.Now()
			if hit {
				st.dragAssetID = hitAsset.ID
			} else {
				st.dragAssetID = 0
			}
		case ui.PointerMove:
			if !st.dragging {
				return
			}
			now := c.Now()
			dx := ev.X - st.dragLastX
			dy := ev.Y - st.dragLastY
			if !st.dragMoved {
				if math.Hypot(float64(ev.X-st.dragStartX), float64(ev.Y-st.dragStartY)) >= 6 {
					st.dragMoved = true
				}
			}
			if st.dragMoved {
				minX, maxX, minY, maxY := quilt.cameraBounds(viewW, viewH, st.zoom)
				wx := -dx / st.zoom
				wy := -dy / st.zoom
				if (st.camX < minX && wx < 0) || (st.camX > maxX && wx > 0) {
					wx *= 0.28
				}
				if (st.camY < minY && wy < 0) || (st.camY > maxY && wy > 0) {
					wy *= 0.28
				}
				st.camX += wx
				st.camY += wy
				if !st.dragLastTime.IsZero() && now.After(st.dragLastTime) {
					dt := float32(now.Sub(st.dragLastTime).Seconds())
					if dt > 0.002 && dt < 0.2 {
						st.velX = st.velX*0.35 + (wx/dt)*0.65
						st.velY = st.velY*0.35 + (wy/dt)*0.65
					}
				}
				s.markDirty(dirtyGalleryCanvas)
				canvasEl.Repaint()
			}
			st.dragLastX, st.dragLastY = ev.X, ev.Y
			st.dragLastTime = now
		case ui.PointerRelease, ui.PointerCancel:
			if !st.dragging {
				return
			}
			wasMoved := st.dragMoved
			wasOnHeart := st.dragOnHeart
			targetID := st.dragAssetID
			st.dragging = false
			draggingSig.Set(false)
			st.dragMoved = false
			st.dragOnHeart = false
			st.dragAssetID = 0
			if ev.Kind == ui.PointerCancel {
				st.velX, st.velY = 0, 0
				s.markDirty(dirtyGalleryCanvas)
				return
			}
			if !wasMoved && targetID > 0 {
				st.velX, st.velY = 0, 0
				if wasOnHeart {
					if a, ok := s.galleryAssetByID(targetID); ok && !a.Invalid {
						s.Dispatch(state.Event{
							Kind:    state.GalleryToggleFavorite,
							Enabled: !a.Favorited,
							Gallery: state.GalleryPayload{AssetID: targetID},
						})
					}
				} else if s.Model.Gallery.SelectMode {
					s.toggleGallerySelect(targetID)
				} else {
					s.gallery.viewer.reset(targetID)
					s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: targetID}})
				}
				return
			}
			if s.motion() {
				startPhysics()
			} else {
				minX, maxX, minY, maxY := quilt.cameraBounds(viewW, viewH, st.zoom)
				st.camX = clampFloat32(st.camX, minX, maxX)
				st.camY = clampFloat32(st.camY, minY, maxY)
				s.markDirty(dirtyGalleryCanvas)
				canvasEl.Repaint()
			}
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		if opaque || len(s.gallery.assets) == 0 {
			return
		}
		quilt := st.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
		viewW, viewH := max(r.W, 480), max(r.H, 360)
		qScreenX0 := viewW/2 + (quilt.originX-st.camX)*st.zoom
		qScreenX1 := viewW/2 + (quilt.originX+quilt.worldW-st.camX)*st.zoom
		qScreenY0 := viewH/2 + (quilt.originY-st.camY)*st.zoom
		solidRows := max(quilt.rows-3, 0)
		qScreenY1 := viewH/2 + (quilt.originY+float32(solidRows)*galleryCanvasUnitH-st.camY)*st.zoom

		dotStep := 48 * st.zoom
		if dotStep >= 22 {
			// If the opaque interior covers the entire viewport, skip dot grid completely.
			if qScreenX0 <= 0 && qScreenX1 >= viewW && qScreenY0 <= 0 && qScreenY1 >= viewH {
				return
			}
			offX := float32(math.Mod(float64(viewW/2-st.camX*st.zoom), float64(dotStep)))
			offY := float32(math.Mod(float64(viewH/2-st.camY*st.zoom), float64(dotStep)))
			if offX < 0 {
				offX += dotStep
			}
			if offY < 0 {
				offY += dotStep
			}
			dotColor := style.RGBA(255, 255, 255, .04)
			for y := r.Y + offY; y < r.Y+r.H; y += dotStep {
				inSolidY := y >= r.Y+qScreenY0 && y <= r.Y+qScreenY1
				for x := r.X + offX; x < r.X+r.W; x += dotStep {
					if inSolidY && x >= r.X+qScreenX0 && x <= r.X+qScreenX1 {
						continue
					}
					p.Fill(ui.Rect{X: x, Y: y, W: 1.5, H: 1.5}, dotColor, 0.75)
				}
			}
		}
	}).Children(func() {
		ui.Dynamic(func() {
			_ = sig.galleryCanvas.Get()
			_ = sig.gallery.Get()
			_ = sig.tone.Get()
			sz := c.Size().Get()
			viewW, viewH := max(sz.Width, 480), max(sz.Height, 360)
			assets := s.gallery.assets
			if len(assets) == 0 {
				return
			}
			st.ensureInit()
			quilt := st.ensureQuilt(assets, s.gallery.rowsRev)
			if st.cameraRev != s.gallery.rowsRev {
				st.recenter(quilt, viewW, viewH)
				st.cameraRev = s.gallery.rowsRev
			}

			tone := s.toneText()
			// Visible row bucket window: tiles span at most 3 atomic rows, so scanning
			// [rowStart-3 .. rowEnd] is strictly O(visible) even for 10,000+ works.
			visMinY := st.camY - viewH/(2*st.zoom)
			visMaxY := st.camY + viewH/(2*st.zoom)
			rowStart := max(0, int(math.Floor(float64((visMinY-quilt.originY)/galleryCanvasUnitH)))-3)
			rowEnd := min(quilt.rows-1, int(math.Ceil(float64((visMaxY-quilt.originY)/galleryCanvasUnitH)))+1)

			// Prefetch margin in world coordinates so horizontal binary search
			// visits only columns intersecting [prefetchMinX, prefetchMaxX].
			prefMinX := st.camX - (viewW/2+320)/st.zoom
			prefMaxX := st.camX + (viewW/2+320)/st.zoom
			// Max tile span is 3 atomic columns.
			minCol := int(math.Floor(float64((prefMinX-quilt.originX)/galleryCanvasUnitW))) - 3
			maxCol := int(math.Ceil(float64((prefMaxX - quilt.originX) / galleryCanvasUnitW)))
			warningColor := s.wishWarningColor()

			for r := rowStart; r <= rowEnd; r++ {
				bucket := quilt.rowBuckets[r]
				startIdx := 0
				if len(bucket) > 12 {
					startIdx = sort.Search(len(bucket), func(i int) bool {
						return quilt.tiles[bucket[i]].col >= minCol
					})
				}
				for bi := startIdx; bi < len(bucket); bi++ {
					qt := quilt.tiles[bucket[bi]]
					if qt.col > maxCol {
						break
					}
					if qt.assetIdx < 0 || qt.assetIdx >= len(assets) {
						continue
					}
					asset := assets[qt.assetIdx]
					wr := quilt.tileWorldRect(qt)
					// Snap both edges to integer DIPs so flush adjacent tiles never show subpixel cracks.
					sx := float32(math.Round(float64(viewW/2 + (wr.X-st.camX)*st.zoom)))
					sy := float32(math.Round(float64(viewH/2 + (wr.Y-st.camY)*st.zoom)))
					sx1 := float32(math.Round(float64(viewW/2 + (wr.X+wr.W-st.camX)*st.zoom)))
					sy1 := float32(math.Round(float64(viewH/2 + (wr.Y+wr.H-st.camY)*st.zoom)))
					sw := max(sx1-sx, 1)
					sh := max(sy1-sy, 1)
					thumbEdge := galleryCanvasTileThumbEdge(sw, sh, s.gallery.dpiScale)

					if sx+sw < -40 || sx > viewW+40 || sy+sh < -40 || sy > viewH+40 {
						if sx+sw >= -320 && sx <= viewW+320 && sy+sh >= -240 && sy <= viewH+240 {
							s.prefetchGalleryThumb(asset, thumbEdge)
						}
						continue
					}
					s.galleryCanvasTile(qt.assetIdx, asset, sx, sy, sw, sh, thumbEdge, opaque, tone, warningColor, draggingSig)
				}
			}
		})
	})
}

func (s *Shell) galleryCanvasTile(
	assetIdx int,
	asset GalleryAsset,
	sx, sy, sw, sh float32,
	thumbEdge int,
	opaque bool,
	tone style.Color,
	warningColor style.Color,
	draggingSig *ui.Signal[bool],
) {
	selected := s.gallery.selected[asset.ID]
	focused := s.Model.Gallery.FocusedID == asset.ID
	meta := s.galleryPreparedAssetMeta(assetIdx, asset)
	label := meta.label

	// Scale corner controls cleanly to match 1x1 compact vs 2x2/3x3 feature tiles.
	compact := sw < 240
	heartRect, heartInset, heartIconSize := galleryCanvasHeartRect(sw, sh)

	bg := style.RGBA(12, 13, 18, 1)
	if opaque {
		bg = s.theme.Surface
	}
	bmp := s.galleryThumb(asset, thumbEdge)
	assetID := asset.ID

	hoveredSig := ui.NewSignal(false)
	isHovered := func() bool {
		return hoveredSig.Get() && !draggingSig.Get()
	}

	// Flush seamless photographic tile: sharp 90° corners, zero gap, zero shadow.
	tile := ui.Box().Key(meta.tileKey).
		Style(
			style.Position(style.Absolute),
			style.Left(sx), style.Top(sy),
			style.Width(sw), style.Height(sh),
			style.Overflow(style.Clip),
			style.Background(bg),
			style.Cursor(func() style.CursorShape {
				if draggingSig.Get() {
					return style.CursorGrabbing
				}
				return style.CursorPointer
			}),
			style.BorderWidth(func() float32 {
				switch {
				case selected || focused || isHovered():
					return 2
				case bmp == nil:
					return 1
				default:
					return 0
				}
			}),
			style.BorderColor(func() style.Color {
				switch {
				case selected:
					return tone
				case focused || isHovered():
					return tone.Alpha(.88)
				case bmp == nil:
					return style.RGBA(255, 255, 255, .06)
				default:
					return style.Transparent
				}
			}),
		).Role(ui.RoleButton).Label(label).Tooltip(label)

	tile.OnHover(func(in bool) {
		hoveredSig.Set(in)
		if in && !s.gallery.canvas.dragging {
			s.gallery.canvas.hoveredID = assetID
		} else if s.gallery.canvas.hoveredID == assetID {
			s.gallery.canvas.hoveredID = 0
		}
	}).ContextMenu(func(m *ui.Menu) {
		if a, ok := s.galleryAssetByID(assetID); ok {
			s.galleryAssetContextMenu(m, a)
		}
	}).Children(func() {
		if bmp != nil {
			// Full-bleed edge-to-edge cover on the seamless wall; clicking opens the uncropped viewer.
			ui.Image(bmp).
				Fit(ui.Cover).Key(meta.imgKey).
				Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).Label(asset.FileName).PassThrough(true)
		} else if asset.IsVideo() && asset.Available && !asset.Invalid {
			iconSz := float32(26)
			if compact {
				iconSz = 20
			}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(5)).PassThrough(true).Children(func() {
				ui.Box().Style(style.TextColor(tone.Alpha(.85))).Children(func() { glyph("\uE714", iconSz) })
				sub := "MP4 录像"
				if asset.VideoCodec != "" {
					sub = asset.VideoCodec + " 录像"
				}
				ui.Text(sub).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			})
		} else {
			placeholder := "加载中…"
			if asset.Invalid {
				placeholder = "媒体已损坏"
			} else if !asset.Available {
				placeholder = "源文件不存在"
			}
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
				ui.Text(placeholder).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			})
		}

		// Calm hover scrim with filename & resolution — absent at rest so the wall breathes.
		if sw >= 140 {
			ui.Show(isHovered, func() {
				scrimH := float32(52)
				if compact {
					scrimH = 40
				}
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(scrimH), ui.GradientFill(ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: style.Transparent, At: 0},
						{Color: style.RGBA(8, 9, 13, .84), At: 1},
					},
				})).PassThrough(true)

				ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Bottom(7), style.Align(style.Center), style.Gap(6)).PassThrough(true).Children(func() {
					name := asset.FileName
					if name == "" {
						name = "未命名作品"
					}
					ui.Text(name).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
					if !compact && !asset.IsVideo() && asset.Width > 0 && asset.Height > 0 {
						mono(fmt.Sprintf("%dx%d", asset.Width, asset.Height), 10).Style(style.TextColor(muted))
					}
				})
			})
		}

		// Minimal corner indicators: error/missing always visible; archive/tags appear subtly on hover.
		ui.DynamicOn(func() bool {
			return asset.Invalid || !asset.Available || (isHovered() && sw >= 170)
		}, func(showStatus bool) {
			if showStatus {
				badgeText, badgeBg, badgeFg := galleryStatusBadge(asset, tone, opaque, warningColor)
				if badgeText != "" {
					ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(20), style.Padding(0, 7), style.Radius(4), style.Align(style.Center), style.Background(badgeBg)).PassThrough(true).Children(func() {
						ui.Text(badgeText).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(badgeFg), style.SingleLine(true))
					})
				}
			} else if asset.HasArchived && sw >= 120 {
				ui.Box().Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Width(5), style.Height(5), style.Radius(2.5), style.Background(tone)).PassThrough(true)
			}
		})

		// Video duration badge stays legible at rest so videos stand out from stills.
		if asset.IsVideo() && sw >= 110 {
			durText := meta.durationText
			pillH := float32(20)
			if compact {
				pillH = 18
			}
			ui.Row().Style(
				style.Position(style.Absolute),
				style.Right(8),
				style.Bottom(func() style.Length {
					if isHovered() && sw >= 140 {
						return style.Px(28)
					}
					return style.Px(8)
				}),
				style.Height(pillH), style.Padding(0, 6), style.Radius(4), style.Gap(4),
				style.Align(style.Center), style.Background(style.RGBA(8, 9, 13, .80)),
			).PassThrough(true).Children(func() {
				ui.Box().Style(style.TextColor(tone)).Children(func() { glyph("\uE768", 8) })
				mono(durText, 10).Style(style.TextColor(paper))
			})
		}

		// Top-right selection badge or favorite heart.
		if s.Model.Gallery.SelectMode {
			checkBg := style.RGBA(12, 13, 16, .74)
			checkBorder := style.RGBA(255, 255, 255, .48)
			if selected {
				checkBg = tone
				checkBorder = tone
			}
			ui.Row().Style(style.Position(style.Absolute), style.Right(heartInset), style.Top(heartInset), style.Width(22), style.Height(22), style.Radius(11), style.Justify(style.Center), style.Align(style.Center), style.Background(checkBg), style.BorderWidth(1.5), style.BorderColor(checkBorder)).PassThrough(true).Children(func() {
				if selected {
					ui.Box().Style(style.TextColor(ink)).Children(func() { glyph("\uE73E", 12) })
				}
			})
		} else if !asset.Invalid && sw >= 110 {
			ui.Show(func() bool {
				return asset.Favorited || isHovered()
			}, func() {
				iconKey := "\uEB51"
				iconColor := paper.Alpha(.85)
				btnBg := style.RGBA(10, 12, 18, .66)
				if asset.Favorited {
					iconKey = "\uEB52"
					iconColor = tone
					btnBg = style.RGBA(10, 12, 18, .78)
				}
				ui.Row().Style(
					style.Position(style.Absolute),
					style.Left(heartRect.X), style.Top(heartRect.Y),
					style.Width(heartRect.W), style.Height(heartRect.H),
					style.Radius(heartRect.W/2),
					style.Justify(style.Center), style.Align(style.Center),
					style.Background(btnBg), style.TextColor(iconColor),
				).PassThrough(true).Children(func() {
					glyph(iconKey, heartIconSize)
				})
			})
		}
	})
}

func (s *Shell) galleryAssetContextMenu(m *ui.Menu, asset GalleryAsset) {
	viewLabel := "查看大图"
	if asset.IsVideo() {
		viewLabel = "播放视频"
	}
	m.Item(viewLabel).OnClick(func() {
		s.gallery.viewer.reset(asset.ID)
		s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	favItem := "加入收藏"
	if asset.Favorited {
		favItem = "取消收藏"
	}
	m.Item(favItem).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.GalleryToggleFavorite, Enabled: !asset.Favorited, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	m.Item("添加到相册…").OnClick(func() {
		s.Dispatch(state.Event{Kind: state.GalleryOpenAlbumModal, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	m.Item("管理标签…").OnClick(func() {
		s.Dispatch(state.Event{Kind: state.GalleryOpenTagModal, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	if !asset.IsVideo() {
		m.Item("设为启动器背景").Disabled(!asset.Available || asset.Invalid).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.GallerySetAsBackground, Gallery: state.GalleryPayload{AssetID: asset.ID}})
		})
	}
	m.Separator()
	if !asset.IsVideo() {
		m.Item("复制图片").Disabled(!asset.Available || asset.Invalid).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.GalleryCopyImage, Gallery: state.GalleryPayload{AssetID: asset.ID}})
		})
	}
	expLabel := "导出图片…"
	if asset.IsVideo() {
		expLabel = "导出视频…"
	}
	m.Item(expLabel).Disabled(!asset.Available || asset.Invalid).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.GalleryExportSingle, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	m.Item("打开文件位置").Disabled(!asset.Available).OnClick(func() {
		s.Dispatch(state.Event{Kind: state.GalleryRevealAsset, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	})
	m.Separator()
	if !asset.HasArchived && asset.Available && !asset.Invalid {
		m.Item("归档副本").OnClick(func() {
			s.Dispatch(state.Event{Kind: state.GalleryArchiveAsset, Gallery: state.GalleryPayload{AssetID: asset.ID}})
		})
	}
	if asset.HasArchived {
		m.Item("删除 Oddward 归档副本…").OnClick(func() {
			s.Dispatch(state.Event{Kind: state.GalleryRequestDeleteArchive, Gallery: state.GalleryPayload{AssetID: asset.ID}})
		})
	}
}
