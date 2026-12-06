// SPDX-License-Identifier: GPL-3.0-or-later

package gacha

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

type diskPoolMeta struct {
	Pool         Pool   `json:"pool"`
	M            int    `json:"m"`
	DrawCount    int    `json:"draw_count"`
	RareCount    int    `json:"rare_count"`
	Average      string `json:"average"`
	PlayerOver   string `json:"player_over"`
	RuleMismatch bool   `json:"rule_mismatch"`
}

type diskMeta struct {
	FetchedAt int64          `json:"fetched_at"`
	Pools     []diskPoolMeta `json:"pools"`
	LuckType  int            `json:"luck_type"`
	LuckTitle string         `json:"luck_title"`
}

type nteRecord struct {
	ItemID string `json:"item_id"`
	TimeMS int64  `json:"time_ms"`
	Pity   int    `json:"pity"`
}

type ntePool struct {
	Records []nteRecord `json:"records"`
}

type nteDocument struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	UID       string           `json:"uid"`
	Source    string           `json:"source"`
	UpdatedAt int64            `json:"updated_at"`
	Pools     map[Pool]ntePool `json:"pools"`
}

func encodeMeta(m SnapshotMeta) diskMeta {
	d := diskMeta{FetchedAt: m.FetchedAt.UnixMilli(), LuckType: m.LuckType, LuckTitle: m.LuckTitle, Pools: make([]diskPoolMeta, len(m.Pools))}
	for i, p := range m.Pools {
		d.Pools[i] = diskPoolMeta(p)
	}
	return d
}

func metaKey(m SnapshotMeta) string { b, _ := json.Marshal(encodeMeta(m)); return string(b) }

// ExportOddward produces the full v1 schema shared with on-disk archives.
// Record and snapshot timestamps are canonical UTC milliseconds.
func ExportOddward(a Archive, now time.Time) ([]byte, error) {
	a, err := normalizeArchive(a, false)
	if err != nil {
		return nil, err
	}
	return exportNormalizedOddward(a, now)
}

func exportNormalizedOddward(a Archive, now time.Time) ([]byte, error) {
	exportedMS := now.UnixMilli()
	if exportedMS < 0 {
		return nil, errors.New("export time must not precede the Unix epoch")
	}
	// Pre-size buffer closely to final JSON length (~96 bytes per record).
	buf := make([]byte, 0, 128+len(a.Records)*96+len(a.Snapshots)*256)
	buf = append(buf, `{"format":"oddward-gacha","version":1,"role_id":`...)
	buf = appendJSONString(buf, a.RoleID)
	buf = append(buf, `,"exported_at":`...)
	buf = strconv.AppendInt(buf, exportedMS, 10)
	buf = append(buf, `,"records":[`...)
	for i, r := range a.Records {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, `{"pool":"`...)
		buf = append(buf, string(r.Pool)...)
		buf = append(buf, `","item_id":`...)
		buf = appendJSONString(buf, r.ItemID)
		buf = append(buf, `,"time_ms":`...)
		buf = strconv.AppendInt(buf, r.At.UnixMilli(), 10)
		buf = append(buf, `,"pity":`...)
		buf = strconv.AppendInt(buf, int64(r.Pity), 10)
		buf = append(buf, `,"luck":`...)
		buf = strconv.AppendInt(buf, int64(r.Luck), 10)
		buf = append(buf, '}')
		if len(buf) > MaxDocumentBytes {
			return nil, errors.New("gacha document exceeds 8 MiB")
		}
	}
	buf = append(buf, `],"snapshots":[`...)
	for i, m := range a.Snapshots {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, `{"fetched_at":`...)
		buf = strconv.AppendInt(buf, m.FetchedAt.UnixMilli(), 10)
		buf = append(buf, `,"pools":[`...)
		for j, p := range m.Pools {
			if j > 0 {
				buf = append(buf, ',')
			}
			buf = append(buf, `{"pool":"`...)
			buf = append(buf, string(p.Pool)...)
			buf = append(buf, `","m":`...)
			buf = strconv.AppendInt(buf, int64(p.M), 10)
			buf = append(buf, `,"draw_count":`...)
			buf = strconv.AppendInt(buf, int64(p.DrawCount), 10)
			buf = append(buf, `,"rare_count":`...)
			buf = strconv.AppendInt(buf, int64(p.RareCount), 10)
			buf = append(buf, `,"average":`...)
			buf = appendJSONString(buf, p.Average)
			buf = append(buf, `,"player_over":`...)
			buf = appendJSONString(buf, p.PlayerOver)
			buf = append(buf, `,"rule_mismatch":`...)
			if p.RuleMismatch {
				buf = append(buf, "true"...)
			} else {
				buf = append(buf, "false"...)
			}
			buf = append(buf, '}')
		}
		buf = append(buf, `],"luck_type":`...)
		buf = strconv.AppendInt(buf, int64(m.LuckType), 10)
		buf = append(buf, `,"luck_title":`...)
		buf = appendJSONString(buf, m.LuckTitle)
		buf = append(buf, '}')
		if len(buf) > MaxDocumentBytes {
			return nil, errors.New("gacha document exceeds 8 MiB")
		}
	}
	buf = append(buf, "]}"...)
	if len(buf) > MaxDocumentBytes {
		return nil, errors.New("gacha document exceeds 8 MiB")
	}
	return buf, nil
}

// appendJSONString appends s encoded identically to encoding/json.Marshal.
func appendJSONString(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x80 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			b, _ := json.Marshal(s)
			return append(dst, b...)
		}
	}
	dst = append(dst, '"')
	dst = append(dst, s...)
	dst = append(dst, '"')
	return dst
}

// ExportNTEUID intentionally omits luck and all snapshots. An anomalous pity
// below one cannot be represented by this format and causes an error.
func ExportNTEUID(a Archive, now time.Time) ([]byte, error) {
	a, err := normalizeArchive(a, false)
	if err != nil {
		return nil, err
	}
	if now.Unix() < 0 {
		return nil, errors.New("update time must not precede the Unix epoch")
	}
	d := nteDocument{Format: "nteuid-gacha", Version: 1, UID: a.RoleID, Source: "tajiduo", UpdatedAt: now.Unix(), Pools: map[Pool]ntePool{Limited: {Records: []nteRecord{}}, Permanent: {Records: []nteRecord{}}, Weapon: {Records: []nteRecord{}}}}
	for _, r := range a.Records {
		if r.Pity < 1 {
			return nil, errors.New("NTEUID cannot represent pity below one")
		}
		p := d.Pools[r.Pool]
		p.Records = append(p.Records, nteRecord{ItemID: r.ItemID, TimeMS: r.At.UnixMilli(), Pity: r.Pity})
		d.Pools[r.Pool] = p
	}
	return marshalBounded(d)
}

func marshalBounded(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxDocumentBytes {
		return nil, errors.New("gacha document exceeds 8 MiB")
	}
	return data, nil
}

// DecodeImport recognizes only the two supported v1 formats. Every object
// rejects duplicate, unknown, missing, and incorrectly cased field names.
func DecodeImport(data []byte) (Imported, error) {
	if len(data) > MaxDocumentBytes {
		return Imported{}, errors.New("gacha document exceeds 8 MiB")
	}
	if !utf8.Valid(data) {
		return Imported{}, errors.New("gacha document must be UTF-8")
	}
	p := jsonScanner{data: data}
	p.skipWS()
	if p.pos >= len(data) || data[p.pos] != '{' {
		return Imported{}, errors.New("gacha document must be a JSON object")
	}
	return p.decodeRoot()
}

type jsonScanner struct {
	data []byte
	pos  int
}

func (p *jsonScanner) skipWS() {
	d := p.data
	i := p.pos
	for i < len(d) {
		switch d[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			p.pos = i
			return
		}
	}
	p.pos = i
}

func (p *jsonScanner) expect(c byte) error {
	p.skipWS()
	if p.pos >= len(p.data) || p.data[p.pos] != c {
		return fmt.Errorf("expected %q in gacha JSON", c)
	}
	p.pos++
	return nil
}

// readStringBytes returns the raw decoded bytes when unescaped (zero-copy into
// p.data) or falls back to encoding/json for escape sequences.
func (p *jsonScanner) readStringBytes() ([]byte, error) {
	p.skipWS()
	d := p.data
	if p.pos >= len(d) || d[p.pos] != '"' {
		return nil, errors.New("expected JSON string")
	}
	start := p.pos
	i := start + 1
	escaped := false
	for i < len(d) {
		c := d[i]
		if c == '"' {
			p.pos = i + 1
			if !escaped {
				return d[start+1 : i], nil
			}
			var s string
			if err := json.Unmarshal(d[start:i+1], &s); err != nil {
				return nil, err
			}
			return []byte(s), nil
		}
		if c == '\\' {
			escaped = true
			i += 2
			continue
		}
		if c < 0x20 {
			return nil, errors.New("control character in JSON string")
		}
		i++
	}
	return nil, errors.New("unterminated JSON string")
}

func (p *jsonScanner) readString() (string, error) {
	b, err := p.readStringBytes()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (p *jsonScanner) readInt64() (int64, error) {
	p.skipWS()
	d := p.data
	start := p.pos
	if start >= len(d) {
		return 0, errors.New("unexpected end of JSON integer")
	}
	i := start
	neg := false
	if d[i] == '-' {
		neg = true
		i++
	}
	if i >= len(d) || d[i] < '0' || d[i] > '9' {
		return 0, errors.New("expected JSON integer")
	}
	if d[i] == '0' && i+1 < len(d) && d[i+1] >= '0' && d[i+1] <= '9' {
		return 0, errors.New("invalid leading zero in JSON integer")
	}
	var u uint64
	const maxPos = uint64(1<<63 - 1)
	const maxNeg = uint64(1 << 63)
	limit := maxPos
	if neg {
		limit = maxNeg
	}
	for i < len(d) && d[i] >= '0' && d[i] <= '9' {
		digit := uint64(d[i] - '0')
		if u > (limit-digit)/10 {
			return 0, errors.New("JSON integer overflow")
		}
		u = u*10 + digit
		i++
	}
	// Reject fractional or exponent forms for integer fields.
	if i < len(d) && (d[i] == '.' || d[i] == 'e' || d[i] == 'E') {
		return 0, errors.New("expected integer, got fraction or exponent")
	}
	p.pos = i
	if neg {
		if u == maxNeg {
			return -1 << 63, nil
		}
		return -int64(u), nil
	}
	return int64(u), nil
}

func (p *jsonScanner) readInt() (int, error) {
	v, err := p.readInt64()
	if err != nil {
		return 0, err
	}
	if int64(int(v)) != v {
		return 0, errors.New("JSON integer overflow")
	}
	return int(v), nil
}

func (p *jsonScanner) readBool() (bool, error) {
	p.skipWS()
	d := p.data
	if bytes.HasPrefix(d[p.pos:], []byte("true")) {
		p.pos += 4
		return true, nil
	}
	if bytes.HasPrefix(d[p.pos:], []byte("false")) {
		p.pos += 5
		return false, nil
	}
	return false, errors.New("expected JSON boolean")
}

// skipValue validates syntax, depth cap, and duplicate keys within any generic
// JSON value so out-of-order root fields or unknown-format payloads are checked
// with identical strictness.
func (p *jsonScanner) skipValue(depth int) error {
	if depth > 32 {
		return errors.New("gacha JSON nesting exceeds limit")
	}
	p.skipWS()
	d := p.data
	if p.pos >= len(d) {
		return errors.New("unexpected end of JSON")
	}
	switch d[p.pos] {
	case '{':
		p.pos++
		p.skipWS()
		if p.pos < len(d) && d[p.pos] == '}' {
			p.pos++
			return nil
		}
		seen := make(map[string]struct{}, 8)
		for {
			k, err := p.readString()
			if err != nil {
				return err
			}
			if _, dup := seen[k]; dup {
				return fmt.Errorf("duplicate JSON field %q", k)
			}
			seen[k] = struct{}{}
			if err := p.expect(':'); err != nil {
				return err
			}
			if err := p.skipValue(depth + 1); err != nil {
				return err
			}
			p.skipWS()
			if p.pos >= len(d) {
				return errors.New("unterminated JSON object")
			}
			if d[p.pos] == ',' {
				p.pos++
				continue
			}
			if d[p.pos] == '}' {
				p.pos++
				return nil
			}
			return errors.New("expected ',' or '}' in JSON object")
		}
	case '[':
		p.pos++
		p.skipWS()
		if p.pos < len(d) && d[p.pos] == ']' {
			p.pos++
			return nil
		}
		for {
			if err := p.skipValue(depth + 1); err != nil {
				return err
			}
			p.skipWS()
			if p.pos >= len(d) {
				return errors.New("unterminated JSON array")
			}
			if d[p.pos] == ',' {
				p.pos++
				continue
			}
			if d[p.pos] == ']' {
				p.pos++
				return nil
			}
			return errors.New("expected ',' or ']' in JSON array")
		}
	case '"':
		_, err := p.readStringBytes()
		return err
	case 't':
		if !bytes.HasPrefix(d[p.pos:], []byte("true")) {
			return errors.New("invalid JSON literal")
		}
		p.pos += 4
		return nil
	case 'f':
		if !bytes.HasPrefix(d[p.pos:], []byte("false")) {
			return errors.New("invalid JSON literal")
		}
		p.pos += 5
		return nil
	case 'n':
		if !bytes.HasPrefix(d[p.pos:], []byte("null")) {
			return errors.New("invalid JSON literal")
		}
		p.pos += 4
		return nil
	default:
		// Strict JSON number syntax validation.
		i := p.pos
		if d[i] == '-' {
			i++
		}
		if i >= len(d) || d[i] < '0' || d[i] > '9' {
			return errors.New("invalid JSON value")
		}
		if d[i] == '0' {
			i++
			if i < len(d) && d[i] >= '0' && d[i] <= '9' {
				return errors.New("invalid JSON number")
			}
		} else {
			for i < len(d) && d[i] >= '0' && d[i] <= '9' {
				i++
			}
		}
		if i < len(d) && d[i] == '.' {
			i++
			if i >= len(d) || d[i] < '0' || d[i] > '9' {
				return errors.New("invalid JSON number")
			}
			for i < len(d) && d[i] >= '0' && d[i] <= '9' {
				i++
			}
		}
		if i < len(d) && (d[i] == 'e' || d[i] == 'E') {
			i++
			if i < len(d) && (d[i] == '+' || d[i] == '-') {
				i++
			}
			if i >= len(d) || d[i] < '0' || d[i] > '9' {
				return errors.New("invalid JSON number")
			}
			for i < len(d) && d[i] >= '0' && d[i] <= '9' {
				i++
			}
		}
		p.pos = i
		return nil
	}
}

func (p *jsonScanner) decodeRoot() (Imported, error) {
	p.pos++ // skip '{'
	p.skipWS()
	if p.pos < len(p.data) && p.data[p.pos] == '}' {
		return Imported{}, fmt.Errorf("%w: missing or invalid format", ErrUnknownFormat)
	}

	type deferredField struct {
		key        string
		start, end int
	}
	var (
		format      string
		formatKnown bool
		deferred    []deferredField
		seenRoot    uint8
		oddVersion  int
		oddRoleID   string
		oddExported int64
		oddRecords  []Record
		oddSnaps    []SnapshotMeta
		nteVersion  int
		nteUID      string
		nteSource   string
		nteUpdated  int64
		nteRecords  []Record
	)

	applyOddwardField := func(key []byte, sc *jsonScanner) error {
		switch string(key) {
		case "format":
			if seenRoot&(1<<0) != 0 {
				return errors.New(`duplicate JSON field "format"`)
			}
			seenRoot |= 1 << 0
			v, err := sc.readString()
			if err != nil {
				return fmt.Errorf("%w: missing or invalid format", ErrUnknownFormat)
			}
			format = v
		case "version":
			if seenRoot&(1<<1) != 0 {
				return errors.New(`duplicate JSON field "version"`)
			}
			seenRoot |= 1 << 1
			v, err := sc.readInt()
			if err != nil {
				return fmt.Errorf("version: %w", err)
			}
			oddVersion = v
		case "role_id":
			if seenRoot&(1<<2) != 0 {
				return errors.New(`duplicate JSON field "role_id"`)
			}
			seenRoot |= 1 << 2
			v, err := sc.readString()
			if err != nil {
				return fmt.Errorf("role_id: %w", err)
			}
			oddRoleID = v
		case "exported_at":
			if seenRoot&(1<<3) != 0 {
				return errors.New(`duplicate JSON field "exported_at"`)
			}
			seenRoot |= 1 << 3
			v, err := sc.readInt64()
			if err != nil {
				return fmt.Errorf("exported_at: %w", err)
			}
			oddExported = v
		case "records":
			if seenRoot&(1<<4) != 0 {
				return errors.New(`duplicate JSON field "records"`)
			}
			seenRoot |= 1 << 4
			recs, err := sc.decodeOddwardRecords()
			if err != nil {
				return fmt.Errorf("records: %w", err)
			}
			oddRecords = recs
		case "snapshots":
			if seenRoot&(1<<5) != 0 {
				return errors.New(`duplicate JSON field "snapshots"`)
			}
			seenRoot |= 1 << 5
			snaps, err := sc.decodeSnapshots()
			if err != nil {
				return fmt.Errorf("snapshots: %w", err)
			}
			oddSnaps = snaps
		default:
			return fmt.Errorf("unknown gacha field %q", string(key))
		}
		return nil
	}

	applyNTEField := func(key []byte, sc *jsonScanner) error {
		switch string(key) {
		case "format":
			if seenRoot&(1<<0) != 0 {
				return errors.New(`duplicate JSON field "format"`)
			}
			seenRoot |= 1 << 0
			v, err := sc.readString()
			if err != nil {
				return fmt.Errorf("%w: missing or invalid format", ErrUnknownFormat)
			}
			format = v
		case "version":
			if seenRoot&(1<<1) != 0 {
				return errors.New(`duplicate JSON field "version"`)
			}
			seenRoot |= 1 << 1
			v, err := sc.readInt()
			if err != nil {
				return fmt.Errorf("version: %w", err)
			}
			nteVersion = v
		case "uid":
			if seenRoot&(1<<2) != 0 {
				return errors.New(`duplicate JSON field "uid"`)
			}
			seenRoot |= 1 << 2
			v, err := sc.readString()
			if err != nil {
				return fmt.Errorf("uid: %w", err)
			}
			nteUID = v
		case "source":
			if seenRoot&(1<<3) != 0 {
				return errors.New(`duplicate JSON field "source"`)
			}
			seenRoot |= 1 << 3
			v, err := sc.readString()
			if err != nil {
				return fmt.Errorf("source: %w", err)
			}
			nteSource = v
		case "updated_at":
			if seenRoot&(1<<4) != 0 {
				return errors.New(`duplicate JSON field "updated_at"`)
			}
			seenRoot |= 1 << 4
			v, err := sc.readInt64()
			if err != nil {
				return fmt.Errorf("updated_at: %w", err)
			}
			nteUpdated = v
		case "pools":
			if seenRoot&(1<<5) != 0 {
				return errors.New(`duplicate JSON field "pools"`)
			}
			seenRoot |= 1 << 5
			recs, err := sc.decodeNTEPools()
			if err != nil {
				return fmt.Errorf("pools: %w", err)
			}
			nteRecords = recs
		default:
			return fmt.Errorf("unknown gacha field %q", string(key))
		}
		return nil
	}

	for {
		key, err := p.readStringBytes()
		if err != nil {
			return Imported{}, err
		}
		if err := p.expect(':'); err != nil {
			return Imported{}, err
		}
		if !formatKnown {
			if string(key) == "format" {
				if seenRoot&(1<<0) != 0 {
					return Imported{}, errors.New(`duplicate JSON field "format"`)
				}
				seenRoot |= 1 << 0
				v, err := p.readString()
				if err != nil {
					return Imported{}, fmt.Errorf("%w: missing or invalid format", ErrUnknownFormat)
				}
				format = v
				formatKnown = true
				switch format {
				case "oddward-gacha":
					for _, df := range deferred {
						sub := jsonScanner{data: p.data[df.start:df.end]}
						if err := applyOddwardField([]byte(df.key), &sub); err != nil {
							return Imported{}, err
						}
					}
					deferred = nil
				case "nteuid-gacha":
					for _, df := range deferred {
						sub := jsonScanner{data: p.data[df.start:df.end]}
						if err := applyNTEField([]byte(df.key), &sub); err != nil {
							return Imported{}, err
						}
					}
					deferred = nil
				default:
					return Imported{}, fmt.Errorf("%w: %q", ErrUnknownFormat, format)
				}
			} else {
				ks := string(key)
				for _, df := range deferred {
					if df.key == ks {
						return Imported{}, fmt.Errorf("duplicate JSON field %q", ks)
					}
				}
				p.skipWS()
				valStart := p.pos
				if err := p.skipValue(1); err != nil {
					return Imported{}, err
				}
				deferred = append(deferred, deferredField{key: ks, start: valStart, end: p.pos})
			}
		} else {
			switch format {
			case "oddward-gacha":
				if err := applyOddwardField(key, p); err != nil {
					return Imported{}, err
				}
			case "nteuid-gacha":
				if err := applyNTEField(key, p); err != nil {
					return Imported{}, err
				}
			}
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return Imported{}, errors.New("unterminated JSON object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return Imported{}, errors.New("expected ',' or '}' in JSON object")
	}

	p.skipWS()
	if p.pos != len(p.data) {
		return Imported{}, errors.New("trailing gacha JSON data")
	}
	if !formatKnown {
		return Imported{}, fmt.Errorf("%w: missing or invalid format", ErrUnknownFormat)
	}
	if seenRoot != (1<<6)-1 {
		return Imported{}, errors.New("missing or unknown gacha fields")
	}

	switch format {
	case "oddward-gacha":
		if oddVersion != 1 || oddExported < 0 {
			return Imported{}, errors.New("unsupported or invalid oddward-gacha version or export time")
		}
		a, err := normalizeArchive(Archive{RoleID: oddRoleID, Records: oddRecords, Snapshots: oddSnaps}, false)
		if err != nil {
			return Imported{}, err
		}
		return Imported{Format: format, Archive: a}, nil
	case "nteuid-gacha":
		if nteVersion != 1 || nteSource != "tajiduo" || nteUpdated < 0 {
			return Imported{}, errors.New("unsupported or invalid nteuid-gacha schema")
		}
		a, err := normalizeArchive(Archive{RoleID: nteUID, Records: nteRecords}, false)
		if err != nil {
			return Imported{}, err
		}
		return Imported{Format: format, Archive: a}, nil
	default:
		return Imported{}, fmt.Errorf("%w: %q", ErrUnknownFormat, format)
	}
}

func (p *jsonScanner) decodeOddwardRecords() ([]Record, error) {
	if err := p.expect('['); err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos < len(p.data) && p.data[p.pos] == ']' {
		p.pos++
		return nil, nil
	}
	est := (len(p.data) - p.pos) / 88
	if est < 16 {
		est = 16
	}
	records := make([]Record, 0, est)
	for {
		rec, err := p.decodeOddwardRecord()
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("unterminated records array")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == ']' {
			p.pos++
			return records, nil
		}
		return nil, errors.New("expected ',' or ']' in records array")
	}
}

func (p *jsonScanner) decodeOddwardRecord() (Record, error) {
	if err := p.expect('{'); err != nil {
		return Record{}, err
	}
	var (
		seen uint8
		rec  Record
	)
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return Record{}, err
		}
		if err := p.expect(':'); err != nil {
			return Record{}, err
		}
		switch string(key) {
		case "pool":
			if seen&(1<<0) != 0 {
				return Record{}, errors.New(`duplicate JSON field "pool"`)
			}
			seen |= 1 << 0
			vb, err := p.readStringBytes()
			if err != nil {
				return Record{}, err
			}
			switch string(vb) {
			case string(Limited):
				rec.Pool = Limited
			case string(Permanent):
				rec.Pool = Permanent
			case string(Weapon):
				rec.Pool = Weapon
			default:
				rec.Pool = Pool(vb)
			}
		case "item_id":
			if seen&(1<<1) != 0 {
				return Record{}, errors.New(`duplicate JSON field "item_id"`)
			}
			seen |= 1 << 1
			v, err := p.readString()
			if err != nil {
				return Record{}, err
			}
			rec.ItemID = v
		case "time_ms":
			if seen&(1<<2) != 0 {
				return Record{}, errors.New(`duplicate JSON field "time_ms"`)
			}
			seen |= 1 << 2
			ms, err := p.readInt64()
			if err != nil {
				return Record{}, err
			}
			rec.At = time.UnixMilli(ms).UTC()
		case "pity":
			if seen&(1<<3) != 0 {
				return Record{}, errors.New(`duplicate JSON field "pity"`)
			}
			seen |= 1 << 3
			v, err := p.readInt()
			if err != nil {
				return Record{}, err
			}
			rec.Pity = v
		case "luck":
			if seen&(1<<4) != 0 {
				return Record{}, errors.New(`duplicate JSON field "luck"`)
			}
			seen |= 1 << 4
			v, err := p.readInt()
			if err != nil {
				return Record{}, err
			}
			rec.Luck = v
		default:
			return Record{}, fmt.Errorf("unknown gacha field %q", string(key))
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return Record{}, errors.New("unterminated record object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return Record{}, errors.New("expected ',' or '}' in record object")
	}
	if seen != (1<<5)-1 {
		return Record{}, errors.New("missing or unknown gacha fields")
	}
	return rec, nil
}

func (p *jsonScanner) decodeSnapshots() ([]SnapshotMeta, error) {
	if err := p.expect('['); err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos < len(p.data) && p.data[p.pos] == ']' {
		p.pos++
		return nil, nil
	}
	var snaps []SnapshotMeta
	for {
		if len(snaps) >= MaxSnapshots {
			return nil, errors.New("too many gacha snapshots")
		}
		m, err := p.decodeSnapshotMeta()
		if err != nil {
			return nil, err
		}
		snaps = append(snaps, m)
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("unterminated snapshots array")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == ']' {
			p.pos++
			return snaps, nil
		}
		return nil, errors.New("expected ',' or ']' in snapshots array")
	}
}

func (p *jsonScanner) decodeSnapshotMeta() (SnapshotMeta, error) {
	if err := p.expect('{'); err != nil {
		return SnapshotMeta{}, err
	}
	var (
		seen uint8
		meta SnapshotMeta
	)
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return SnapshotMeta{}, err
		}
		if err := p.expect(':'); err != nil {
			return SnapshotMeta{}, err
		}
		switch string(key) {
		case "fetched_at":
			if seen&(1<<0) != 0 {
				return SnapshotMeta{}, errors.New(`duplicate JSON field "fetched_at"`)
			}
			seen |= 1 << 0
			ms, err := p.readInt64()
			if err != nil {
				return SnapshotMeta{}, err
			}
			meta.FetchedAt = time.UnixMilli(ms).UTC()
		case "pools":
			if seen&(1<<1) != 0 {
				return SnapshotMeta{}, errors.New(`duplicate JSON field "pools"`)
			}
			seen |= 1 << 1
			pools, err := p.decodePoolMetas()
			if err != nil {
				return SnapshotMeta{}, err
			}
			meta.Pools = pools
		case "luck_type":
			if seen&(1<<2) != 0 {
				return SnapshotMeta{}, errors.New(`duplicate JSON field "luck_type"`)
			}
			seen |= 1 << 2
			v, err := p.readInt()
			if err != nil {
				return SnapshotMeta{}, err
			}
			meta.LuckType = v
		case "luck_title":
			if seen&(1<<3) != 0 {
				return SnapshotMeta{}, errors.New(`duplicate JSON field "luck_title"`)
			}
			seen |= 1 << 3
			v, err := p.readString()
			if err != nil {
				return SnapshotMeta{}, err
			}
			meta.LuckTitle = v
		default:
			return SnapshotMeta{}, fmt.Errorf("unknown gacha field %q", string(key))
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return SnapshotMeta{}, errors.New("unterminated snapshot object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return SnapshotMeta{}, errors.New("expected ',' or '}' in snapshot object")
	}
	if seen != (1<<4)-1 {
		return SnapshotMeta{}, errors.New("missing or unknown gacha fields")
	}
	return meta, nil
}

func (p *jsonScanner) decodePoolMetas() ([]PoolMeta, error) {
	if err := p.expect('['); err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos < len(p.data) && p.data[p.pos] == ']' {
		p.pos++
		return []PoolMeta{}, nil
	}
	pools := make([]PoolMeta, 0, 3)
	for {
		pm, err := p.decodePoolMeta()
		if err != nil {
			return nil, err
		}
		pools = append(pools, pm)
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("unterminated snapshot pools array")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == ']' {
			p.pos++
			return pools, nil
		}
		return nil, errors.New("expected ',' or ']' in snapshot pools array")
	}
}

func (p *jsonScanner) decodePoolMeta() (PoolMeta, error) {
	if err := p.expect('{'); err != nil {
		return PoolMeta{}, err
	}
	var (
		seen uint8
		pm   PoolMeta
	)
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return PoolMeta{}, err
		}
		if err := p.expect(':'); err != nil {
			return PoolMeta{}, err
		}
		switch string(key) {
		case "pool":
			if seen&(1<<0) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "pool"`)
			}
			seen |= 1 << 0
			v, err := p.readString()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.Pool = Pool(v)
		case "m":
			if seen&(1<<1) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "m"`)
			}
			seen |= 1 << 1
			v, err := p.readInt()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.M = v
		case "draw_count":
			if seen&(1<<2) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "draw_count"`)
			}
			seen |= 1 << 2
			v, err := p.readInt()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.DrawCount = v
		case "rare_count":
			if seen&(1<<3) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "rare_count"`)
			}
			seen |= 1 << 3
			v, err := p.readInt()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.RareCount = v
		case "average":
			if seen&(1<<4) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "average"`)
			}
			seen |= 1 << 4
			v, err := p.readString()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.Average = v
		case "player_over":
			if seen&(1<<5) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "player_over"`)
			}
			seen |= 1 << 5
			v, err := p.readString()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.PlayerOver = v
		case "rule_mismatch":
			if seen&(1<<6) != 0 {
				return PoolMeta{}, errors.New(`duplicate JSON field "rule_mismatch"`)
			}
			seen |= 1 << 6
			v, err := p.readBool()
			if err != nil {
				return PoolMeta{}, err
			}
			pm.RuleMismatch = v
		default:
			return PoolMeta{}, fmt.Errorf("unknown gacha field %q", string(key))
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return PoolMeta{}, errors.New("unterminated pool meta object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return PoolMeta{}, errors.New("expected ',' or '}' in pool meta object")
	}
	if seen != (1<<7)-1 {
		return PoolMeta{}, errors.New("missing or unknown gacha fields")
	}
	return pm, nil
}

func (p *jsonScanner) decodeNTEPools() ([]Record, error) {
	if err := p.expect('{'); err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos < len(p.data) && p.data[p.pos] == '}' {
		p.pos++
		return nil, nil
	}
	var (
		seenPools uint8
		records   []Record
	)
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return nil, err
		}
		var pool Pool
		var bit uint8
		switch string(key) {
		case string(Limited):
			pool, bit = Limited, 1<<0
		case string(Permanent):
			pool, bit = Permanent, 1<<1
		case string(Weapon):
			pool, bit = Weapon, 1<<2
		default:
			return nil, fmt.Errorf("unknown gacha pool %q", string(key))
		}
		if seenPools&bit != 0 {
			return nil, fmt.Errorf("duplicate JSON field %q", string(key))
		}
		seenPools |= bit
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		records, err = p.decodeNTEPoolObj(pool, records)
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("unterminated pools object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			return records, nil
		}
		return nil, errors.New("expected ',' or '}' in pools object")
	}
}

func (p *jsonScanner) decodeNTEPoolObj(pool Pool, records []Record) ([]Record, error) {
	if err := p.expect('{'); err != nil {
		return nil, err
	}
	var seen bool
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return nil, err
		}
		if string(key) != "records" {
			return nil, fmt.Errorf("unknown gacha field %q", string(key))
		}
		if seen {
			return nil, errors.New(`duplicate JSON field "records"`)
		}
		seen = true
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		if err := p.expect('['); err != nil {
			return nil, err
		}
		p.skipWS()
		if p.pos < len(p.data) && p.data[p.pos] == ']' {
			p.pos++
		} else {
			for {
				rec, err := p.decodeNTERecord(pool)
				if err != nil {
					return nil, err
				}
				records = append(records, rec)
				p.skipWS()
				if p.pos >= len(p.data) {
					return nil, errors.New("unterminated NTE records array")
				}
				if p.data[p.pos] == ',' {
					p.pos++
					continue
				}
				if p.data[p.pos] == ']' {
					p.pos++
					break
				}
				return nil, errors.New("expected ',' or ']' in NTE records array")
			}
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("unterminated NTE pool object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return nil, errors.New("expected ',' or '}' in NTE pool object")
	}
	if !seen {
		return nil, errors.New("missing or unknown gacha fields")
	}
	return records, nil
}

func (p *jsonScanner) decodeNTERecord(pool Pool) (Record, error) {
	if err := p.expect('{'); err != nil {
		return Record{}, err
	}
	var (
		seen uint8
		rec  = Record{Pool: pool, Luck: LuckUnknown}
	)
	for {
		key, err := p.readStringBytes()
		if err != nil {
			return Record{}, err
		}
		if err := p.expect(':'); err != nil {
			return Record{}, err
		}
		switch string(key) {
		case "item_id":
			if seen&(1<<0) != 0 {
				return Record{}, errors.New(`duplicate JSON field "item_id"`)
			}
			seen |= 1 << 0
			v, err := p.readString()
			if err != nil {
				return Record{}, err
			}
			rec.ItemID = v
		case "time_ms":
			if seen&(1<<1) != 0 {
				return Record{}, errors.New(`duplicate JSON field "time_ms"`)
			}
			seen |= 1 << 1
			ms, err := p.readInt64()
			if err != nil {
				return Record{}, err
			}
			rec.At = time.UnixMilli(ms).UTC()
		case "pity":
			if seen&(1<<2) != 0 {
				return Record{}, errors.New(`duplicate JSON field "pity"`)
			}
			seen |= 1 << 2
			v, err := p.readInt()
			if err != nil {
				return Record{}, err
			}
			if v < 1 {
				return Record{}, errors.New("NTEUID pity must be at least one")
			}
			rec.Pity = v
		default:
			return Record{}, fmt.Errorf("unknown gacha field %q", string(key))
		}
		p.skipWS()
		if p.pos >= len(p.data) {
			return Record{}, errors.New("unterminated NTE record object")
		}
		if p.data[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.data[p.pos] == '}' {
			p.pos++
			break
		}
		return Record{}, errors.New("expected ',' or '}' in NTE record object")
	}
	if seen != (1<<3)-1 {
		return Record{}, errors.New("missing or unknown gacha fields")
	}
	return rec, nil
}
