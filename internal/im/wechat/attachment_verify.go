package wechat

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/im"
)

// verifyDecryptedAttachment compares the plaintext against the size and MD5 the
// platform reported. This catches the rare wrong-key payload whose random bytes
// happen to end in valid PKCS#7 padding. Both values are optional: a FILE
// message missing len or md5, and every IMAGE message (which carries neither),
// only get the padding check.
func verifyDecryptedAttachment(data []byte, msg *im.IncomingMessage) error {
	if msg.FileSize > 0 && int64(len(data)) != msg.FileSize {
		return fmt.Errorf("%w: size %d, expected %d", im.ErrAttachmentCorrupt, len(data), msg.FileSize)
	}
	want := strings.ToLower(strings.TrimSpace(msg.Extra["md5"]))
	if want == "" {
		return nil
	}
	sum := md5.Sum(data)
	if got := hex.EncodeToString(sum[:]); got != want {
		return fmt.Errorf("%w: md5 %s, expected %s", im.ErrAttachmentCorrupt, got, want)
	}
	return nil
}
