// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
)

const (
	maxXMLBytes    = 8 << 20
	maxFileBytes   = 32 << 30
	maxPakBytes    = 64 << 30
	maxTargetBytes = 1 << 40
	maxTargets     = 4096
	maxEntries     = 65536
	maxBlocks      = 128
	maxXMLDepth    = 32
)

var (
	ErrMalformedManifest = errors.New("malformed game metadata")
	ErrTooLarge          = errors.New("game metadata exceeds limit")
	ErrPathUnsafe        = errors.New("unsafe game resource path")
)

// Object identifies a content-addressed object by its lowercase MD5 and size.
type Object struct {
	MD5  string
	Size int64
}

func (o Object) String() string { return o.MD5 + "." + strconv.FormatInt(o.Size, 10) }

func validMD5(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < 32; i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func validObject(o Object, limit int64) bool {
	return o.Size > 0 && o.Size <= limit && validMD5(o.MD5)
}

func checkXMLAttrs(attrs []xml.Attr) error {
	const maxAttributes = 64
	if len(attrs) > maxAttributes {
		return ErrTooLarge
	}
	if len(attrs) <= 8 {
		for i, attr := range attrs {
			name := attr.Name.Local
			if attr.Name.Space != "" || name == "xmlns" {
				return ErrMalformedManifest
			}
			for j := 0; j < i; j++ {
				if attrs[j].Name.Local == name {
					return ErrMalformedManifest
				}
			}
		}
		return nil
	}
	attributes := make(map[string]struct{}, len(attrs))
	for _, attr := range attrs {
		name := attr.Name.Local
		if _, duplicate := attributes[name]; duplicate || attr.Name.Space != "" || name == "xmlns" {
			return ErrMalformedManifest
		}
		attributes[name] = struct{}{}
	}
	return nil
}

// walkXML validates the single unnamespaced XML envelope in one streaming pass
// and invokes onStart/onEnd for each element so callers can parse without a
// second xml.Unmarshal reflection pass.
func walkXML(data []byte, root string, onStart func(depth int, tok xml.StartElement) error, onEnd func(depth int, name string)) error {
	if len(data) > maxXMLBytes {
		return ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	d := xml.NewDecoder(bytes.NewReader(data))
	seenRoot, depth := false, 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ErrMalformedManifest
		}
		switch tok := token.(type) {
		case xml.Directive:
			return ErrMalformedManifest
		case xml.StartElement:
			if depth == 0 {
				if seenRoot || tok.Name.Local != root {
					return ErrMalformedManifest
				}
				seenRoot = true
			}
			depth++
			if depth > maxXMLDepth || tok.Name.Space != "" {
				return ErrMalformedManifest
			}
			if err := checkXMLAttrs(tok.Attr); err != nil {
				return err
			}
			if onStart != nil {
				if err := onStart(depth, tok); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if onEnd != nil {
				onEnd(depth, tok.Name.Local)
			}
			depth--
		case xml.CharData:
			if depth == 0 {
				for _, b := range tok {
					if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
						return ErrMalformedManifest
					}
				}
			}
		}
	}
	if !seenRoot || depth != 0 {
		return ErrMalformedManifest
	}
	return nil
}

// A protocol document is a single unnamespaced XML tree. Check the envelope
// before unmarshalling so ignored fields and trailing input are checked too.
func decodeXML(data []byte, root string, dst any) error {
	if err := walkXML(data, root, nil, nil); err != nil {
		return err
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if xml.Unmarshal(data, dst) != nil {
		return ErrMalformedManifest
	}
	return nil
}
