package font

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"sync"
)

const embeddedFallbackPath = "embedded:InkGridSansSC-Regular.ttf"

//go:embed assets/notosanssc_subset.ttf.gz
var embeddedNotoSansSCGZ []byte

var (
	embeddedOnce sync.Once
	embeddedTTF  []byte
	embeddedErr  error
)

// EmbeddedFallbackTTF returns the decompressed built-in SIL OFL-1.1 static Regular (wght=400)
// CJK TrueType subset (covering printable ASCII, Latin-1, CJK punctuation/symbols, full GB2312
// Level-1 + Level-2 6,763 characters, and all InkGrid built-in/marketplace characters).
func EmbeddedFallbackTTF() ([]byte, error) {
	embeddedOnce.Do(func() {
		gr, err := gzip.NewReader(bytes.NewReader(embeddedNotoSansSCGZ))
		if err != nil {
			embeddedErr = fmt.Errorf("open embedded CJK font gzip: %w", err)
			return
		}
		defer gr.Close()
		embeddedTTF, embeddedErr = io.ReadAll(gr)
	})
	return embeddedTTF, embeddedErr
}

// RegisterEmbeddedFallback registers the built-in CJK TrueType font under DefaultFontFamily
// when no host or container CJK TrueType font was found on disk.
func (r *Registry) RegisterEmbeddedFallback() error {
	data, err := EmbeddedFallbackTTF()
	if err != nil {
		return err
	}
	return r.RegisterBytes(DefaultFontFamily, data, embeddedFallbackPath)
}
