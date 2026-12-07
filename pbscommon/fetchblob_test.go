package pbscommon

import (
	"encoding/binary"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fetchTestBlob(payload []byte) []byte {
	out := append([]byte(nil), blobUncompressedMagic...)
	out = binary.LittleEndian.AppendUint32(out, crc32.ChecksumIEEE(payload))
	return append(out, payload...)
}

func serveBlob(t *testing.T, body []byte, status int) *PBSClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("file-name") != "nimbus-acls.json.gz.blob" {
			t.Errorf("asked for %q", r.URL.Query().Get("file-name"))
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return &PBSClient{BaseURL: srv.URL, AuthID: "a", Secret: "b", Client: *srv.Client()}
}

func TestFetchBlobReadsAPlainBlobEvenWithAKeyAttached(t *testing.T) {
	pbs := serveBlob(t, fetchTestBlob([]byte("hello")), 200)
	cc, err := NewCryptConfig(upstreamTestKey(t))
	if err != nil {
		t.Fatal(err)
	}
	pbs.crypt = cc
	got, err := pbs.FetchBlob("nimbus-acls.json.gz.blob")
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFetchBlobDecryptsAnEncryptedBlob(t *testing.T) {
	cc, err := NewCryptConfig(upstreamTestKey(t))
	if err != nil {
		t.Fatal(err)
	}
	enc, err := cc.EncodeEncryptedBlob([]byte("secret acls"))
	if err != nil {
		t.Fatal(err)
	}
	pbs := serveBlob(t, enc, 200)
	pbs.crypt = cc
	got, err := pbs.FetchBlob("nimbus-acls.json.gz.blob")
	if err != nil || string(got) != "secret acls" {
		t.Fatalf("got %q, %v", got, err)
	}
	// The same bytes with no key attached say so, rather than returning noise.
	pbs.crypt = nil
	if _, err := pbs.FetchBlob("nimbus-acls.json.gz.blob"); err == nil || !strings.Contains(err.Error(), "no key") {
		t.Fatalf("want a no-key error, got %v", err)
	}
}

func TestFetchBlobRefusesShortOrMissingOnes(t *testing.T) {
	if _, err := serveBlob(t, []byte("abc"), 200).FetchBlob("nimbus-acls.json.gz.blob"); err == nil {
		t.Fatal("a 3-byte body was accepted")
	}
	if _, err := serveBlob(t, []byte("not found"), 404).FetchBlob("nimbus-acls.json.gz.blob"); err == nil {
		t.Fatal("a 404 was accepted")
	}
}
