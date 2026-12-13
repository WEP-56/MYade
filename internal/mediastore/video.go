package mediastore

import (
	"bytes"
	"encoding/binary"
	"math/bits"
)

// Only identify the container and a video track; decoding remains the user's
// choice in their local player. Reject audio-only files and renamed HTML/URLs.
func videoType(b []byte) (string, error) {
	if len(b) >= 16 && string(b[4:8]) == "ftyp" && mp4Video(b) {
		return "video/mp4", nil
	}
	if bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) && webmVideo(b) {
		return "video/webm", nil
	}
	return "", errInvalid
}

// Walk sized MP4 boxes rather than searching mdat for an arbitrary marker.
func mp4Box(b []byte) (string, []byte, []byte) {
	if len(b) < 8 {
		return "", nil, nil
	}
	n := uint64(binary.BigEndian.Uint32(b))
	offset := uint64(8)
	switch n {
	case 0:
		n = uint64(len(b))
	case 1:
		if len(b) < 16 {
			return "", nil, nil
		}
		n = binary.BigEndian.Uint64(b[8:])
		offset = 16
	}
	if n < offset || n > uint64(len(b)) {
		return "", nil, nil
	}
	return string(b[4:8]), b[offset:n], b[n:]
}

func mp4Video(b []byte) bool {
	ftyp, body, rest := mp4Box(b)
	if ftyp != "ftyp" || len(body) < 8 || len(body) > 1024 || len(body)%4 != 0 {
		return false
	}
	brand := false
	for i := 0; i < len(body); i += 4 {
		if i == 4 {
			continue
		}
		switch string(body[i : i+4]) {
		case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "avc1", "mp41", "mp42", "M4V ", "dash", "MSNV":
			brand = true
		}
	}
	if !brand {
		return false
	}
	track, payload := false, false
	for n := 0; len(rest) > 0 && n < 4096; n++ {
		kind, child, next := mp4Box(rest)
		switch kind {
		case "":
			return false
		case "moov":
			track = track || mp4Track(child, 0)
		case "mdat":
			payload = payload || len(child) > 0
		}
		rest = next
	}
	return len(rest) == 0 && track && payload
}

func mp4Track(b []byte, depth int) bool {
	for n := 0; len(b) > 0 && n < 128; n++ {
		kind, child, rest := mp4Box(b)
		if kind == [3]string{"trak", "mdia", "hdlr"}[depth] {
			if depth == 2 {
				if len(child) >= 12 && string(child[8:12]) == "vide" {
					return true
				}
			} else if mp4Track(child, depth+1) {
				return true
			}
		}
		b = rest
	}
	return false
}

// EBML IDs retain their marker bit, size fields don't. Streaming segments
// or clusters may carry unknown length; all reads stay within their parent.
func ebml(b []byte) (int, []byte, []byte) {
	if len(b) < 2 {
		return 0, nil, nil
	}
	ni := bits.LeadingZeros8(b[0]) + 1
	if ni > 4 || ni >= len(b) {
		return 0, nil, nil
	}
	id := 0
	for _, v := range b[:ni] {
		id = id<<8 | int(v)
	}
	b = b[ni:]
	ns := bits.LeadingZeros8(b[0]) + 1
	if ns > 8 || ns > len(b) {
		return 0, nil, nil
	}
	size := uint64(b[0] & (0xff >> ns))
	for _, v := range b[1:ns] {
		size = size<<8 | uint64(v)
	}
	b = b[ns:]
	if size == (uint64(1)<<(7*ns))-1 && (id == 0x18538067 || id == 0x1f43b675) {
		size = uint64(len(b))
	}
	if size > uint64(len(b)) {
		return 0, nil, nil
	}
	return id, b[:size], b[size:]
}

func ebmlFind(b []byte, id int) []byte {
	for n := 0; len(b) > 0 && n < 256; n++ {
		kind, child, rest := ebml(b)
		if kind == id {
			return child
		}
		b = rest
	}
	return nil
}

func webmVideo(b []byte) bool {
	_, header, rest := ebml(b)
	if string(ebmlFind(header, 0x4282)) != "webm" {
		return false
	}
	segment := ebmlFind(rest, 0x18538067)
	tracks := ebmlFind(segment, 0x1654ae6b)
	if len(ebmlFind(segment, 0x1f43b675)) == 0 {
		return false
	}
	for n := 0; len(tracks) > 0 && n < 128; n++ {
		kind, track, next := ebml(tracks)
		if kind == 0xae && bytes.Equal(bytes.TrimLeft(ebmlFind(track, 0x83), "\x00"), []byte{1}) {
			return true
		}
		tracks = next
	}
	return false
}
