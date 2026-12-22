package wechat

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/im"
	secutils "github.com/Tencent/WeKnora/internal/utils"
)

func newCiphertextServer(t *testing.T, ciphertext []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write(ciphertext); err != nil {
			t.Errorf("write ciphertext: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func plainMD5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

// TestDownloadFileVerifiesDecryptedAttachment covers the path where WeChat's
// CDN deduplication reuses an old blob while the message carries a fresh key.
// The wrong-key case leaves FileSize and md5 unset so only the padding check
// can reject it: a lenient decoder must not be rescued by the size assertion.
func TestDownloadFileVerifiesDecryptedAttachment(t *testing.T) {
	secutils.SetSSRFWhitelistFromRaw("127.0.0.1")
	t.Cleanup(func() { secutils.SetSSRFWhitelistFromRaw("") })

	key := []byte("0123456789abcdef")
	plaintext := []byte("%PDF-1.7 real document bytes")
	server := newCiphertextServer(t, encryptAES128ECB(t, plaintext, key))

	cases := []struct {
		name        string
		aesKey      []byte
		size        int64
		md5         string
		wantCorrupt bool
	}{
		{name: "wrong key", aesKey: []byte("fedcba9876543210"), wantCorrupt: true},
		{name: "size mismatch", aesKey: key, size: int64(len(plaintext)) + 1, wantCorrupt: true},
		{
			name:        "md5 mismatch",
			aesKey:      key,
			size:        int64(len(plaintext)),
			md5:         "00000000000000000000000000000000",
			wantCorrupt: true,
		},
		{
			name:   "matching size and md5",
			aesKey: key,
			size:   int64(len(plaintext)),
			md5:    plainMD5Hex(plaintext),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			extra := map[string]string{"aes_key": base64.StdEncoding.EncodeToString(tc.aesKey)}
			if tc.md5 != "" {
				extra["md5"] = tc.md5
			}
			reader, _, err := (&Adapter{}).DownloadFile(context.Background(), &im.IncomingMessage{
				FileKey:  server.URL,
				FileName: "doc.pdf",
				FileSize: tc.size,
				Extra:    extra,
			})
			if tc.wantCorrupt {
				if !errors.Is(err, im.ErrAttachmentCorrupt) {
					t.Fatalf("DownloadFile() error = %v, want ErrAttachmentCorrupt", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("DownloadFile() error = %v, want nil", err)
			}
			defer func() { _ = reader.Close() }()
			got, err := io.ReadAll(reader)
			if err != nil {
				t.Fatalf("ReadAll() error = %v", err)
			}
			if string(got) != string(plaintext) {
				t.Fatalf("decrypted content = %q, want %q", got, plaintext)
			}
		})
	}
}

func TestParseMessageCarriesFileLenAndMD5(t *testing.T) {
	plaintext := []byte("%PDF-1.7 real document bytes")
	msg := (&LongPollClient{}).parseMessage(&weixinMessage{
		MessageType:  1,
		MessageID:    42,
		FromUserID:   "user-1",
		ContextToken: "ctx",
		ItemList: []messageItem{{
			Type: 4,
			FileItem: &fileItem{
				Media:    &cdnMedia{EncryptQueryParam: "q", AESKey: "a2V5"},
				FileName: "doc.pdf",
				Len:      "28",
				MD5:      plainMD5Hex(plaintext),
			},
		}},
	})
	if msg == nil {
		t.Fatal("parseMessage() = nil, want FILE message")
	}
	if msg.MessageType != im.MessageTypeFile {
		t.Fatalf("MessageType = %v, want file", msg.MessageType)
	}
	if msg.FileSize != int64(len(plaintext)) {
		t.Fatalf("FileSize = %d, want %d", msg.FileSize, len(plaintext))
	}
	if msg.Extra["md5"] != plainMD5Hex(plaintext) {
		t.Fatalf("Extra[md5] = %q, want %q", msg.Extra["md5"], plainMD5Hex(plaintext))
	}
}
