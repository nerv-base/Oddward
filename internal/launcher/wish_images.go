// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"image"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"golang.org/x/image/draw"
)

// wishIconWorkers bounds in-flight icon loads. The game-media cache already
// allows four concurrent fetches, and one worker per slot keeps every download
// paired with exactly one decode of at most a 96-pixel RGBA. Four saturates the
// first screen without letting a scroll pile up work; see
// BenchmarkIconFirstScreen20.
const wishIconWorkers = 4

// Transient icon failures back off, so a flaky source is retried later in the
// same session instead of being cached as failed forever. A 404 is a permanent
// answer from the source and waits for the cache's own negative TTL.
const (
	wishIconRetryBase      = time.Second
	wishIconRetryMax       = 30 * time.Second
	wishIconNotFoundRetry  = 24 * time.Hour
	wishIconRetryDoublings = 5 // attempts whose delay doubles before clamping
)

// wishIconTrace reports one delivered load to the benchmark. The shell leaves
// trace nil; production code pays one nil check per icon. ThumbHit means the
// pixels came from the decoded-thumbnail cache, so StartedAt and LoadedAt
// bracket one small read instead of a source fetch.
type wishIconTrace struct {
	ID          string
	ThumbHit    bool
	QueuedAt    time.Time
	StartedAt   time.Time
	LoadedAt    time.Time
	DecodedAt   time.Time
	DeliveredAt time.Time
}

type wishIconResult struct {
	id         string
	generation uint64
	pixels     *image.RGBA
	err        error
	cancelled  bool
	thumbHit   bool
	workerDone bool
	queuedAt   time.Time
	startedAt  time.Time
	loadedAt   time.Time
	decodedAt  time.Time
}

type wishIconLoad struct {
	cancel context.CancelFunc
}

type wishIconFailure struct {
	attempts int
	retryAt  time.Time
}

type wishIconJob struct {
	id       string
	queuedAt time.Time
}

// wishIconTailQueue holds overflow icons beyond the initial wishIconWorkers
// slots so active workers can drain a warm first screen without waiting a full
// 16 ms frame interval per 4-icon batch, while b.inflight keeps only the
// actively running items.
type wishIconTailQueue struct {
	mu         sync.Mutex
	generation uint64
	cancelled  bool
	items      []wishIconJob
	running    map[string]context.CancelFunc
	parentCtx  context.Context
}

func (q *wishIconTailQueue) next() (wishIconJob, context.Context, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cancelled || len(q.items) == 0 {
		return wishIconJob{}, nil, false
	}
	job := q.items[0]
	q.items = q.items[1:]
	ctx, cancel := context.WithCancel(q.parentCtx)
	if q.running == nil {
		q.running = make(map[string]context.CancelFunc)
	}
	q.running[job.id] = cancel
	return job, ctx, true
}

func (q *wishIconTailQueue) finish(id string) {
	q.mu.Lock()
	if cancel := q.running[id]; cancel != nil {
		cancel()
		delete(q.running, id)
	}
	q.mu.Unlock()
}

func (q *wishIconTailQueue) isRunning(id string) bool {
	q.mu.Lock()
	_, ok := q.running[id]
	q.mu.Unlock()
	return ok
}

func (q *wishIconTailQueue) replacePending(items []wishIconJob) {
	q.mu.Lock()
	if !q.cancelled {
		q.items = items
	}
	q.mu.Unlock()
}

func (q *wishIconTailQueue) prune(painted, pinned map[string]bool) {
	q.mu.Lock()
	for id, cancel := range q.running {
		if !painted[id] && !pinned[id] {
			cancel()
		}
	}
	q.mu.Unlock()
}

func (q *wishIconTailQueue) cancelAll() {
	q.mu.Lock()
	q.cancelled = true
	q.items = nil
	for id, cancel := range q.running {
		cancel()
		delete(q.running, id)
	}
	q.mu.Unlock()
}

// All maps, bitmaps, queue, retry and LRU entries belong to the UI thread.
// Workers only read their arguments and write their own result; at most
// wishIconWorkers of them exist, so decode memory stays bounded even if a
// source ignores cancellation.
type wishIconMedia struct {
	cache    map[string]*ui.Bitmap
	lruList  list.List
	lruNodes map[string]*list.Element
	wanted   []string
	queued   map[string]bool
	failures map[string]wishIconFailure
	inflight map[string]*wishIconLoad
	painted  map[string]bool // ids the view asked for during the last paint
	pinned   map[string]bool
	queuedAt map[string]time.Time
	tail     *wishIconTailQueue

	generation     uint64
	generationInit bool
	activeWorkers  int
	active         bool // any load in flight; the page reads this for invalidation
	out            chan wishIconResult

	// thumbs caches decoded icons across restarts; nil when DataDir is unset.
	thumbs *gamemedia.ThumbCache

	trace func(wishIconTrace)
}

func (s *Shell) wishIconsEnabled() bool {
	return s.ctx != nil && s.ctx.Err() == nil && !s.Model.Closed &&
		(s.Model.Page == state.WishAnalysis || s.Model.Page == state.GameData) &&
		s.Model.Overlay == state.NoOverlay && s.WishImages != nil
}

func (s *Shell) wishIconGeneration() uint64 {
	if s.Model.Page == state.GameData {
		return (uint64(state.GameData) << 56) ^ s.Model.CheckIn.StatusToken
	}
	return s.Model.Wish.Token
}

// wishThumbCache returns the decoded-icon store, creating it on first use. It
// is nil when the shell has no data directory, which turns the disk cache off.
func (s *Shell) wishThumbCache() *gamemedia.ThumbCache {
	b := &s.wishIcons
	if b.thumbs == nil && s.DataDir != "" {
		b.thumbs = gamemedia.NewThumbCache(filepath.Join(s.DataDir, "cache", "wish-thumbs"))
	}
	return b.thumbs
}

// syncWishImages runs once per frame, before painting. It drains finished loads
// on the UI thread, cancels loads whose icon has left the view, and starts new
// loads in paint order. No I/O, decode or SQL runs here.
func (s *Shell) syncWishImages() {
	b := &s.wishIcons
	enabled := s.wishIconsEnabled()
	generation := s.wishIconGeneration()
	if !b.generationInit {
		b.generation = generation
		b.generationInit = true
	} else if b.generation != generation {
		// Switching roles or pages invalidates queued work and every result
		// still in flight; their slots stay occupied until they report, so
		// decode concurrency never exceeds wishIconWorkers.
		b.generation = generation
		b.cancelAll()
		b.wanted = nil
		b.queued = nil
		b.pinned = nil
	}
	delivered := b.drain(enabled)
	if delivered {
		if s.Model.Page == state.GameData {
			s.markDirty(dirtyGameData)
		} else {
			s.markDirty(dirtyWish)
		}
	}
	if !enabled {
		b.cancelAll()
		b.wanted = nil
		b.queued = nil
		b.painted = nil
		b.pinned = nil
		return
	}
	didPaint := len(b.painted) > 0
	if didPaint {
		// The previous paint did not ask for this icon and no prefetch pinned
		// it: it left the viewport.
		for id, load := range b.inflight {
			if !b.painted[id] && !b.pinned[id] && load.cancel != nil {
				load.cancel()
			}
		}
		if b.tail != nil {
			b.tail.prune(b.painted, b.pinned)
		}
		clear(b.painted)
	} else if b.painted == nil {
		b.painted = make(map[string]bool)
	}
	wanted := b.wanted
	b.wanted = b.wanted[:0]
	clear(b.queued)
	now := time.Now()
	var batch []wishIconJob
	for _, id := range wanted {
		if b.cache[id] != nil || b.inflight[id] != nil {
			continue
		}
		if b.tail != nil && b.tail.isRunning(id) {
			continue
		}
		if failure, ok := b.failures[id]; ok && now.Before(failure.retryAt) {
			continue
		}
		queuedAt := now
		if b.trace != nil {
			if queued := b.queuedAt[id]; !queued.IsZero() {
				queuedAt = queued
			}
		}
		batch = append(batch, wishIconJob{id: id, queuedAt: queuedAt})
	}
	if b.activeWorkers == 0 {
		b.tail = nil
	}
	slots := wishIconWorkers - b.activeWorkers
	if len(batch) == 0 {
		if didPaint && b.tail != nil {
			b.tail.replacePending(nil)
		}
		return
	}
	startCount := min(slots, len(batch))
	overflow := batch[startCount:]
	if len(overflow) > 0 {
		if b.tail == nil || b.tail.generation != b.generation || b.tail.cancelled {
			b.tail = &wishIconTailQueue{generation: b.generation, parentCtx: s.ctx}
		}
		if b.trace != nil {
			for _, job := range overflow {
				delete(b.queuedAt, job.id)
			}
		}
		b.tail.replacePending(overflow)
	} else if b.tail != nil {
		b.tail.replacePending(nil)
	}
	for i := 0; i < startCount; i++ {
		if b.trace != nil {
			delete(b.queuedAt, batch[i].id)
		}
		s.startWishIconWorker(batch[i], b.tail)
	}
}

// drain hands every finished result to the UI state. A stale, cancelled or
// failed load frees its slot without touching the bitmap cache.
func (b *wishIconMedia) drain(enabled bool) bool {
	delivered := false
	for b.out != nil {
		select {
		case r := <-b.out:
			delete(b.inflight, r.id)
			if r.workerDone && b.activeWorkers > 0 {
				b.activeWorkers--
			}
			b.active = len(b.inflight) > 0 || b.activeWorkers > 0
			if r.cancelled || r.generation != b.generation || !enabled {
				delete(b.queuedAt, r.id)
				continue
			}
			if r.err != nil {
				b.fail(r.id, r.err)
				continue
			}
			if r.pixels == nil {
				continue
			}
			delete(b.failures, r.id)
			b.remember(r.id, ui.NewBitmap(r.pixels))
			delivered = true
			if b.trace != nil {
				b.trace(wishIconTrace{ID: r.id, ThumbHit: r.thumbHit, QueuedAt: r.queuedAt, StartedAt: r.startedAt, LoadedAt: r.loadedAt, DecodedAt: r.decodedAt, DeliveredAt: time.Now()})
			}
		default:
			return delivered
		}
	}
	return delivered
}

// fail schedules the next attempt. Attempts grow the backoff so a source that
// keeps failing is asked rarely, and a later session frame still retries it.
func (b *wishIconMedia) fail(id string, err error) {
	failure := b.failures[id]
	failure.attempts++
	delay := wishIconRetryBase
	for i := 1; i < failure.attempts && i < wishIconRetryDoublings; i++ {
		delay *= 2
	}
	if delay > wishIconRetryMax {
		delay = wishIconRetryMax
	}
	if errors.Is(err, gamemedia.ErrNotFound) || errors.Is(err, gamemedia.ErrUnknownItem) {
		delay = wishIconNotFoundRetry
	}
	failure.retryAt = time.Now().Add(delay)
	if b.failures == nil {
		b.failures = make(map[string]wishIconFailure)
	}
	b.failures[id] = failure
}

// startWishIconWorker launches one bounded worker goroutine starting with head
// and continuing with any overflow items in tail. Total concurrent workers
// never exceed wishIconWorkers, and b.inflight holds only the initial active
// slots (at most wishIconWorkers).
func (s *Shell) startWishIconWorker(head wishIconJob, tail *wishIconTailQueue) {
	b := &s.wishIcons
	if b.out == nil {
		b.out = make(chan wishIconResult, 32)
	}
	if b.inflight == nil {
		b.inflight = make(map[string]*wishIconLoad)
	}
	headCtx, headCancel := context.WithCancel(s.ctx)
	b.inflight[head.id] = &wishIconLoad{cancel: headCancel}
	b.activeWorkers++
	b.active = true
	source, thumbs, out, life, wake, generation := s.WishImages, s.wishThumbCache(), b.out, s.ctx, s.wake, b.generation
	go func() {
		job, ctx := head, headCtx
		fromTail := false
		for {
			startedAt := time.Now()
			var pixels *image.RGBA
			var err error
			thumbHit := false
			edge := wishIconEdgeFor(job.id)
			if ctx.Err() == nil && thumbs != nil {
				pixels = thumbs.Load(job.id, edge)
				thumbHit = pixels != nil
			}
			loadedAt := time.Now()
			decodedAt := loadedAt
			if !thumbHit && ctx.Err() == nil {
				var data []byte
				data, err = source.Image(ctx, job.id)
				loadedAt = time.Now()
				if err == nil && ctx.Err() == nil {
					pixels, err = decodeWishIconAt(data, edge)
				}
				decodedAt = time.Now()
				if err == nil && thumbs != nil {
					_ = thumbs.Save(job.id, edge, pixels)
				}
			}
			cancelled := ctx.Err() != nil
			if cancelled {
				pixels, err = nil, nil
			}
			if fromTail && tail != nil {
				tail.finish(job.id)
			} else {
				headCancel()
			}
			if life.Err() != nil {
				return
			}
			var nextJob wishIconJob
			var nextCtx context.Context
			var hasNext bool
			if tail != nil && life.Err() == nil {
				nextJob, nextCtx, hasNext = tail.next()
			}
			select {
			case out <- wishIconResult{
				id: job.id, generation: generation, pixels: pixels, err: err,
				cancelled: cancelled, thumbHit: thumbHit, workerDone: !hasNext,
				queuedAt: job.queuedAt, startedAt: startedAt, loadedAt: loadedAt, decodedAt: decodedAt,
			}:
				if wake != nil && life.Err() == nil {
					wake()
				}
			case <-life.Done():
				if hasNext {
					tail.finish(nextJob.id)
				}
				return
			}
			if !hasNext {
				return
			}
			job, ctx, fromTail = nextJob, nextCtx, true
		}
	}()
}

func (b *wishIconMedia) cancelAll() {
	for _, load := range b.inflight {
		if load.cancel != nil {
			load.cancel()
		}
	}
	if b.tail != nil {
		b.tail.cancelAll()
		b.tail = nil
	}
}

// resetWishIcons drops queued and in-flight icons after the visible archive
// changed. It records the new generation first, so the syncWishImages in the
// same frame keeps the prefetch that follows instead of wiping it.
func (s *Shell) resetWishIcons() {
	b := &s.wishIcons
	b.generation = s.wishIconGeneration()
	b.generationInit = true
	b.cancelAll()
	b.wanted = nil
	b.queued = nil
	b.pinned = nil
}

// clearWishIconMemoryCache drops decoded icon bitmaps and negative-retry
// backoff after the user explicitly clears launcher icon caches.
func (s *Shell) clearWishIconMemoryCache() {
	b := &s.wishIcons
	b.cancelAll()
	b.wanted = nil
	b.queued = nil
	b.pinned = nil
	b.painted = nil
	clear(b.cache)
	clear(b.lruNodes)
	b.lruList.Init()
	clear(b.failures)
}

// wishIcon is called by the paint in viewport order. It returns a cached bitmap
// or queues the id; repeated calls for one id in a frame are free.
func (s *Shell) wishIcon(id string) *ui.Bitmap {
	delete(s.wishIcons.pinned, id)
	return s.requestWishIcon(id, false)
}

// prefetchWishIcon warms an icon the first screen is about to paint. The pin
// keeps its load alive until the paint has asked for it once; see wishIconMedia.
func (s *Shell) prefetchWishIcon(id string) *ui.Bitmap {
	return s.requestWishIcon(id, true)
}

func (s *Shell) requestWishIcon(id string, pinned bool) *ui.Bitmap {
	b := &s.wishIcons
	if bitmap := b.cache[id]; bitmap != nil {
		if b.painted == nil {
			b.painted = make(map[string]bool)
		}
		b.painted[id] = true
		b.remember(id, bitmap)
		return bitmap
	}
	if !s.wishIconsEnabled() {
		return nil
	}
	gen := s.wishIconGeneration()
	if !b.generationInit {
		b.generation = gen
		b.generationInit = true
	} else if b.generation != gen {
		// The page or role token advanced before the next sync ran; retire the
		// previous generation now so icons queued by this paint are kept.
		b.generation = gen
		b.cancelAll()
		b.wanted = nil
		b.queued = nil
		b.pinned = nil
	}
	if b.painted == nil {
		b.painted = make(map[string]bool)
	}
	b.painted[id] = true
	if b.queued[id] || b.inflight[id] != nil {
		if pinned {
			b.pin(id)
		}
		return nil
	}
	if failure, ok := b.failures[id]; ok && time.Now().Before(failure.retryAt) {
		return nil
	}
	if b.queued == nil {
		b.queued = make(map[string]bool)
	}
	b.queued[id] = true
	b.wanted = append(b.wanted, id)
	if !b.active || b.activeWorkers < wishIconWorkers {
		s.schedulePump()
	}
	if pinned {
		b.pin(id)
	}
	if b.trace != nil {
		if b.queuedAt == nil {
			b.queuedAt = make(map[string]time.Time)
		}
		// The first request keeps the clock: an icon that has to wait several
		// frames for a free worker reports the whole wait, not the last frame.
		if _, waiting := b.queuedAt[id]; !waiting {
			b.queuedAt[id] = time.Now()
		}
	}
	return nil
}

func (b *wishIconMedia) pin(id string) {
	if b.pinned == nil {
		b.pinned = make(map[string]bool)
	}
	b.pinned[id] = true
}

func (b *wishIconMedia) remember(id string, bitmap *ui.Bitmap) {
	if b.cache == nil {
		b.cache = make(map[string]*ui.Bitmap)
		b.lruNodes = make(map[string]*list.Element)
	}
	b.cache[id] = bitmap
	if node, ok := b.lruNodes[id]; ok {
		b.lruList.MoveToBack(node)
	} else {
		b.lruNodes[id] = b.lruList.PushBack(id)
	}
	for b.lruList.Len() > wishIconCacheSize {
		front := b.lruList.Front()
		oldID := front.Value.(string)
		b.lruList.Remove(front)
		delete(b.lruNodes, oldID)
		delete(b.cache, oldID)
	}
}

func wishIconEdgeFor(id string) int {
	if strings.HasPrefix(id, "detail:") {
		return wishDetailDecodeEdge
	}
	return wishIconDecodeEdge
}

// Decode only on the worker, with byte, header and pixel budgets before allocating
// the source image. Preserve aspect ratio; the view places the result with contain.
func decodeWishIcon(data []byte) (*image.RGBA, error) {
	return decodeWishIconAt(data, wishIconDecodeEdge)
}

func decodeWishIconAt(data []byte, maxEdge int) (*image.RGBA, error) {
	if maxEdge <= 0 {
		maxEdge = wishIconDecodeEdge
	}
	if len(data) == 0 || len(data) > 2<<20 {
		return nil, errors.New("wish icon exceeds byte budget or is empty")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 || int64(config.Width)*int64(config.Height) > 8<<20 {
		return nil, errors.New("wish icon exceeds pixel budget")
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := config.Width, config.Height
	if w <= maxEdge && h <= maxEdge {
		if rgba, ok := picture.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
			return rgba, nil
		}
		pixels := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Copy(pixels, image.Point{}, picture, picture.Bounds(), draw.Src, nil)
		return pixels, nil
	}
	if w >= h {
		h = max(1, h*maxEdge/w)
		w = maxEdge
	} else {
		w = max(1, w*maxEdge/h)
		h = maxEdge
	}
	return scaleWishIconToRGBA(picture, w, h), nil
}

func scaleWishIconToRGBA(src image.Image, dstW, dstH int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 || dstW > wishIconDecodeEdge {
		draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
		return dst
	}
	var x0Buf, x1Buf [wishIconDecodeEdge]int
	var wxBuf [wishIconDecodeEdge]uint32
	x0s, x1s, wxs := x0Buf[:dstW], x1Buf[:dstW], wxBuf[:dstW]
	maxX := int64(sw-1) << 16
	for x := 0; x < dstW; x++ {
		pos := ((int64(x)*2+1)*int64(sw)<<15)/int64(dstW) - (1 << 15)
		if pos < 0 {
			pos = 0
		} else if pos > maxX {
			pos = maxX
		}
		xi := int(pos >> 16)
		x0s[x] = xi
		if xi+1 < sw {
			x1s[x] = xi + 1
		} else {
			x1s[x] = xi
		}
		wxs[x] = uint32((pos >> 8) & 0xff)
	}
	maxY := int64(sh-1) << 16
	switch im := src.(type) {
	case *image.RGBA:
		sp, dp := im.Pix, dst.Pix
		ss, ds := im.Stride, dst.Stride
		for y := 0; y < dstH; y++ {
			pos := ((int64(y)*2+1)*int64(sh)<<15)/int64(dstH) - (1 << 15)
			if pos < 0 {
				pos = 0
			} else if pos > maxY {
				pos = maxY
			}
			y0 := int(pos >> 16)
			y1 := min(y0+1, sh-1)
			wy := uint32((pos >> 8) & 0xff)
			iy := 256 - wy
			row0, row1, dRow := y0*ss, y1*ss, y*ds
			for x := 0; x < dstW; x++ {
				wx := wxs[x]
				ix := 256 - wx
				w00, w10, w01, w11 := ix*iy, wx*iy, ix*wy, wx*wy
				i00, i10, i01, i11 := row0+x0s[x]*4, row0+x1s[x]*4, row1+x0s[x]*4, row1+x1s[x]*4
				di := dRow + x*4
				dp[di+0] = uint8((w00*uint32(sp[i00+0]) + w10*uint32(sp[i10+0]) + w01*uint32(sp[i01+0]) + w11*uint32(sp[i11+0]) + 32768) >> 16)
				dp[di+1] = uint8((w00*uint32(sp[i00+1]) + w10*uint32(sp[i10+1]) + w01*uint32(sp[i01+1]) + w11*uint32(sp[i11+1]) + 32768) >> 16)
				dp[di+2] = uint8((w00*uint32(sp[i00+2]) + w10*uint32(sp[i10+2]) + w01*uint32(sp[i01+2]) + w11*uint32(sp[i11+2]) + 32768) >> 16)
				dp[di+3] = uint8((w00*uint32(sp[i00+3]) + w10*uint32(sp[i10+3]) + w01*uint32(sp[i01+3]) + w11*uint32(sp[i11+3]) + 32768) >> 16)
			}
		}
		return dst
	case *image.NRGBA:
		sp, dp := im.Pix, dst.Pix
		ss, ds := im.Stride, dst.Stride
		for y := 0; y < dstH; y++ {
			pos := ((int64(y)*2+1)*int64(sh)<<15)/int64(dstH) - (1 << 15)
			if pos < 0 {
				pos = 0
			} else if pos > maxY {
				pos = maxY
			}
			y0 := int(pos >> 16)
			y1 := min(y0+1, sh-1)
			wy := uint32((pos >> 8) & 0xff)
			iy := 256 - wy
			row0, row1, dRow := y0*ss, y1*ss, y*ds
			for x := 0; x < dstW; x++ {
				wx := wxs[x]
				ix := 256 - wx
				w00, w10, w01, w11 := ix*iy, wx*iy, ix*wy, wx*wy
				i00, i10, i01, i11 := row0+x0s[x]*4, row0+x1s[x]*4, row1+x0s[x]*4, row1+x1s[x]*4
				di := dRow + x*4
				a00, a10, a01, a11 := uint32(sp[i00+3]), uint32(sp[i10+3]), uint32(sp[i01+3]), uint32(sp[i11+3])
				if (a00 & a10 & a01 & a11) == 255 {
					dp[di+0] = uint8((w00*uint32(sp[i00+0]) + w10*uint32(sp[i10+0]) + w01*uint32(sp[i01+0]) + w11*uint32(sp[i11+0]) + 32768) >> 16)
					dp[di+1] = uint8((w00*uint32(sp[i00+1]) + w10*uint32(sp[i10+1]) + w01*uint32(sp[i01+1]) + w11*uint32(sp[i11+1]) + 32768) >> 16)
					dp[di+2] = uint8((w00*uint32(sp[i00+2]) + w10*uint32(sp[i10+2]) + w01*uint32(sp[i01+2]) + w11*uint32(sp[i11+2]) + 32768) >> 16)
					dp[di+3] = 255
				} else {
					p00, p10, p01, p11 := w00*a00, w10*a10, w01*a01, w11*a11
					dp[di+0] = uint8((p00*uint32(sp[i00+0]) + p10*uint32(sp[i10+0]) + p01*uint32(sp[i01+0]) + p11*uint32(sp[i11+0]) + 32768*255) / (65536 * 255))
					dp[di+1] = uint8((p00*uint32(sp[i00+1]) + p10*uint32(sp[i10+1]) + p01*uint32(sp[i01+1]) + p11*uint32(sp[i11+1]) + 32768*255) / (65536 * 255))
					dp[di+2] = uint8((p00*uint32(sp[i00+2]) + p10*uint32(sp[i10+2]) + p01*uint32(sp[i01+2]) + p11*uint32(sp[i11+2]) + 32768*255) / (65536 * 255))
					dp[di+3] = uint8((p00 + p10 + p01 + p11 + 32768) >> 16)
				}
			}
		}
		return dst
	}
	draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}
