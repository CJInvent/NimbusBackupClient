package pbscommon

// What a backup server, or whoever can write to its storage, may send
// (security audit 2026-12-22, C5).

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hostilePlain(data []byte) []byte {
	out := append([]byte{}, UncompressedBlobMagic[:]...)
	out = binary.LittleEndian.AppendUint32(out, BlobCRC(data))
	return append(out, data...)
}

// didx builds a one-chunk dynamic index for data under digest.
func hostileDidx(end uint64, digest [32]byte) []byte {
	raw := make([]byte, 4096)
	copy(raw, didxMagic)
	entry := binary.LittleEndian.AppendUint64(nil, end)
	entry = append(entry, digest[:]...)
	sum := sha256.Sum256(entry)
	copy(raw[32:64], sum[:])
	return append(raw, entry...)
}

func hostileServe(t *testing.T, files map[string][]byte, chunks map[string][]byte) *PBSClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		var ok bool
		if r.URL.Path == "/download" {
			b, ok = files[r.URL.Query().Get("file-name")]
		} else {
			b, ok = chunks[r.URL.Query().Get("digest")]
		}
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &PBSClient{BaseURL: srv.URL, Client: *srv.Client()}
}

// A peer that accepts TCP and says nothing.
func TestASilentPeerDoesNotHoldTheSession(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	oldDial, oldUpgrade := sessionDialTimeout, sessionUpgradeTimeout
	sessionDialTimeout, sessionUpgradeTimeout = 200*time.Millisecond, 200*time.Millisecond
	defer func() { sessionDialTimeout, sessionUpgradeTimeout = oldDial, oldUpgrade }()
	c := &PBSClient{BaseURL: "https://" + ln.Addr().String(), CertFingerPrint: strings.Repeat("aa", 32)}
	c.Connect(false, "host")
	done := make(chan error, 1)
	go func() { _, err := c.DownloadPreviousToBytes("backup.pxar.didx"); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a peer that said nothing opened a session")
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting for a peer that says nothing")
	}
}

func hostileHdr(typ, size uint64) []byte {
	return binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint64(nil, typ), size)
}

func mustNotPanic(t *testing.T, f func()) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v", r)
		}
	}()
	f()
}

// Hostile pxar header sizes.
func TestAnArchiveRecordCannotClaimANegativeSize(t *testing.T) {
	mustNotPanic(t, func() { NewPXARReader(append(hostileHdr(PXAR_FILENAME, 1<<63+16), make([]byte, 64)...)).ListEntries() })
}

func TestAnArchiveCannotSendTheReaderBack(t *testing.T) {
	// 16 filler bytes via an unknown record, then a record whose size is -16.
	data := append(hostileHdr(1, 16), hostileHdr(PXAR_GOODBYE, ^uint64(0)-15)...)
	done := make(chan struct{})
	go func() { NewPXARReader(data).ListEntries(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("32-byte archive never finishes parsing")
	}
}

func TestAnArchiveCutShortIsAnError(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		os.WriteFile(filepath.Join(root, n), []byte(strings.Repeat(n, 100)), 0o644)
	}
	var buf bytes.Buffer
	a := &PXARArchive{ArchiveName: "x", WriteCB: func(b []byte) error { buf.Write(b); return nil }}
	a.WriteDir(root, "", true)
	cut := bytes.Index(buf.Bytes(), []byte(strings.Repeat("a", 100))) + 100
	es, err := NewPXARReader(buf.Bytes()[:cut]).ListEntries()
	if err == nil {
		t.Errorf("archive cut before files b and c: %d entries, err=nil", len(es))
	}
}

// Hostile FIDX header: 4096 bytes claiming a huge disk.
func TestAnIndexHeaderDoesNotSizeAnything(t *testing.T) {
	raw := make([]byte, 4096)
	copy(raw, fidxMagic)
	binary.LittleEndian.PutUint64(raw[64:], 1<<62)
	binary.LittleEndian.PutUint64(raw[72:], 1)
	mustNotPanic(t, func() {
		if _, err := parseFIDX(raw); err != nil {
			t.Log("refused:", err)
		}
	})
}

// DIDX total is unbounded; gui does make([]byte, size) with it.
func TestAnIndexEntryIsAtMostOneChunk(t *testing.T) {
	ix, err := parseDIDXIndex("catalog.pcat1.didx", hostileDidx(1<<45, sha256.Sum256(nil)))
	if err == nil {
		t.Errorf("one chunk of %d bytes accepted (PBS maximum is 16 MiB)", ix.total)
	}
}

// Catalog directories that share one child table.
func TestSharedCatalogTablesDoNotMultiply(t *testing.T) {
	data := append([]byte{}, catalog_magic...)
	table := func(body []byte) uint64 {
		at := uint64(len(data))
		data = append_u64_7bit(data, uint64(len(body)))
		data = append(data, body...)
		return at
	}
	prev := table(append_u64_7bit(nil, 0))
	const levels = 20
	for i := 0; i < levels; i++ {
		at := uint64(len(data))
		b := append_u64_7bit(nil, 2)
		for _, n := range []byte("ab") {
			b = append(b, 'd', 1, n)
			b = append_u64_7bit(b, at-prev)
		}
		prev = table(b)
	}
	at := uint64(len(data))
	b := append_u64_7bit(nil, 1)
	b = append(b, 'd', 1, 'r')
	b = append_u64_7bit(b, at-prev)
	root := table(b)
	data = binary.LittleEndian.AppendUint64(data, root)
	es, err := ParseCatalog(data)
	if err == nil && len(es) > 1000 {
		t.Errorf("%d-byte catalog became %d entries", len(data), len(es))
	}
}

// zstd expansion before any digest check.
func TestAChunkDoesNotInflatePastItsLimit(t *testing.T) {
	enc := (&PBSClient{}).encoder()
	z := enc.EncodeAll(make([]byte, 256<<20), nil)
	blob := append([]byte{}, CompressedBlobMagic[:]...)
	blob = binary.LittleEndian.AppendUint32(blob, BlobCRC(z))
	blob = append(blob, z...)
	c := hostileServe(t, nil, map[string][]byte{"d": blob})
	b, err := c.GetChunkData("d")
	if err == nil && len(b) > 16<<20 {
		t.Errorf("%d-byte chunk expanded to %d bytes in memory; caller has not checked the digest yet", len(blob), len(b))
	}
}
