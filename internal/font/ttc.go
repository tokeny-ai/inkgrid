package font

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"github.com/signintech/gopdf/fontmaker/core"
)

var (
	errInvalidFontHeader = errors.New("invalid SFNT/TTC font header")
	errUnsupportedCFF    = errors.New("CFF/OpenType (OTTO) outlines are not supported by pure-Go PDF subsetter; TrueType (glyf) required")
	errNoValidTTCFace    = errors.New("TTC collection contains no PDF-compatible TrueType (glyf) face")
)

// droppedTTCTables lists embedded bitmap / legacy tables omitted when unpacking a .ttc face into a
// standalone .ttf so browser @font-face OTS validation and PDF subsetting stay lean and strict.
var droppedTTCTables = map[string]bool{
	"BDF ": true,
	"CBDT": true,
	"CBLC": true,
	"DSIG": true,
	"EBDT": true,
	"EBLC": true,
	"EBSC": true,
	"sbix": true,
}

type sfntTableSlice struct {
	tag  string
	data []byte
}

// normalizeTTFBytes validates standalone TrueType (.ttf) bytes or unpacks the first PDF-compatible
// TrueType face from a TrueType Collection (.ttc). CFF/OpenType ("OTTO") fonts are rejected up
// front so AutoDiscover never stops on a font that gopdf cannot embed at PDF export time.
func normalizeTTFBytes(data []byte) ([]byte, error) {
	if len(data) < 12 {
		return nil, errInvalidFontHeader
	}
	if string(data[:4]) == "ttcf" {
		return unpackFirstTrueTypeFromTTC(data)
	}
	if err := validatePDFCompatibleTTF(data); err != nil {
		return nil, err
	}
	return data, nil
}

func validatePDFCompatibleTTF(data []byte) error {
	if len(data) < 12 {
		return errInvalidFontHeader
	}
	if string(data[:4]) == "OTTO" {
		return errUnsupportedCFF
	}
	if binary.BigEndian.Uint32(data[:4]) != 0x00010000 {
		return errInvalidFontHeader
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if numTables <= 0 || numTables > 128 || 12+16*numTables > len(data) {
		return errInvalidFontHeader
	}
	var hasGlyf, hasLoca bool
	for i := range numTables {
		rec := 12 + 16*i
		tag := string(data[rec : rec+4])
		off := uint64(binary.BigEndian.Uint32(data[rec+8 : rec+12]))
		ln := uint64(binary.BigEndian.Uint32(data[rec+12 : rec+16]))
		if off+ln > uint64(len(data)) {
			return fmt.Errorf("font table %q out of bounds", tag)
		}
		switch tag {
		case "glyf":
			hasGlyf = ln > 0
		case "loca":
			hasLoca = ln > 0
		}
	}
	if !hasGlyf || !hasLoca {
		return errors.New("missing TrueType glyf/loca outline tables")
	}
	var parser core.TTFParser
	if err := parser.ParseFontData(data); err != nil {
		return fmt.Errorf("gopdf TTF validation: %w", err)
	}
	return nil
}

func unpackFirstTrueTypeFromTTC(ttc []byte) ([]byte, error) {
	if len(ttc) < 16 {
		return nil, errInvalidFontHeader
	}
	numFonts := int(binary.BigEndian.Uint32(ttc[8:12]))
	if numFonts <= 0 || numFonts > 64 || 12+4*numFonts > len(ttc) {
		return nil, errInvalidFontHeader
	}
	for i := range numFonts {
		faceOff := binary.BigEndian.Uint32(ttc[12+4*i : 16+4*i])
		ttf, err := extractTTCFace(ttc, faceOff)
		if err != nil {
			continue
		}
		if err := validatePDFCompatibleTTF(ttf); err == nil {
			return ttf, nil
		}
	}
	return nil, errNoValidTTCFace
}

func extractTTCFace(ttc []byte, faceOff uint32) ([]byte, error) {
	if uint64(faceOff)+12 > uint64(len(ttc)) {
		return nil, errInvalidFontHeader
	}
	if binary.BigEndian.Uint32(ttc[faceOff:faceOff+4]) != 0x00010000 {
		return nil, errUnsupportedCFF
	}
	numTables := int(binary.BigEndian.Uint16(ttc[faceOff+4 : faceOff+6]))
	if numTables <= 0 || numTables > 128 || uint64(faceOff)+12+16*uint64(numTables) > uint64(len(ttc)) {
		return nil, errInvalidFontHeader
	}

	kept := make([]sfntTableSlice, 0, numTables)
	var hasGlyf, hasLoca, hasHead bool
	totalPayload := 0
	for i := range numTables {
		rec := int(faceOff) + 12 + 16*i
		tag := string(ttc[rec : rec+4])
		if droppedTTCTables[tag] {
			continue
		}
		off := uint64(binary.BigEndian.Uint32(ttc[rec+8 : rec+12]))
		ln := uint64(binary.BigEndian.Uint32(ttc[rec+12 : rec+16]))
		if off+ln > uint64(len(ttc)) {
			return nil, fmt.Errorf("TTC table %q out of bounds", tag)
		}
		slice := ttc[off : off+ln]
		switch tag {
		case "glyf":
			hasGlyf = ln > 0
		case "loca":
			hasLoca = ln > 0
		case "head":
			if ln < 12 {
				return nil, errInvalidFontHeader
			}
			hasHead = true
			headCopy := make([]byte, ln)
			copy(headCopy, slice)
			// Zero checkSumAdjustment before computing table & file checksums.
			binary.BigEndian.PutUint32(headCopy[8:12], 0)
			slice = headCopy
		}
		kept = append(kept, sfntTableSlice{tag: tag, data: slice})
		totalPayload += (int(ln) + 3) &^ 3
	}
	if !hasGlyf || !hasLoca || !hasHead {
		return nil, errors.New("TTC face missing required TrueType tables")
	}

	sort.Slice(kept, func(i, j int) bool { return kept[i].tag < kept[j].tag })

	nt := uint16(len(kept))
	sr, es := uint16(1), uint16(0)
	for sr*2 <= nt {
		sr *= 2
		es++
	}
	sr *= 16
	rs := nt*16 - sr

	headerSize := 12 + 16*int(nt)
	var out bytes.Buffer
	out.Grow(headerSize + totalPayload)

	var hdr [12]byte
	binary.BigEndian.PutUint32(hdr[0:4], 0x00010000)
	binary.BigEndian.PutUint16(hdr[4:6], nt)
	binary.BigEndian.PutUint16(hdr[6:8], sr)
	binary.BigEndian.PutUint16(hdr[8:10], es)
	binary.BigEndian.PutUint16(hdr[10:12], rs)
	out.Write(hdr[:])

	curOff := uint32(headerSize)
	headOffset := -1
	for _, tbl := range kept {
		if tbl.tag == "head" {
			headOffset = int(curOff)
		}
		var rec [16]byte
		copy(rec[0:4], tbl.tag)
		binary.BigEndian.PutUint32(rec[4:8], sfntChecksum(tbl.data))
		binary.BigEndian.PutUint32(rec[8:12], curOff)
		binary.BigEndian.PutUint32(rec[12:16], uint32(len(tbl.data)))
		out.Write(rec[:])
		curOff += uint32((len(tbl.data) + 3) &^ 3)
	}

	var pad [4]byte
	for _, tbl := range kept {
		out.Write(tbl.data)
		if rem := len(tbl.data) % 4; rem != 0 {
			out.Write(pad[:4-rem])
		}
	}

	res := out.Bytes()
	if headOffset >= 0 && headOffset+12 <= len(res) {
		binary.BigEndian.PutUint32(res[headOffset+8:headOffset+12], 0xB1B0AFBA-sfntChecksum(res))
	}
	return res, nil
}

func sfntChecksum(b []byte) uint32 {
	var sum uint32
	n := len(b) &^ 3
	for i := 0; i < n; i += 4 {
		sum += binary.BigEndian.Uint32(b[i : i+4])
	}
	if n < len(b) {
		var tail [4]byte
		copy(tail[:], b[n:])
		sum += binary.BigEndian.Uint32(tail[:])
	}
	return sum
}
