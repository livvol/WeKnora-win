// Package wechat implements the WeChat personal account IM adapter for WeKnora
// via the Tencent iLink Bot API (ilinkai.weixin.qq.com).
package wechat

import (
	"crypto/aes"
	"fmt"
)

// decryptAES128ECB decrypts data encrypted with AES-128-ECB and removes its
// PKCS#7 padding. iLink media files are encrypted with a 16-byte AES key using
// ECB mode. Invalid padding is reported as an error: accepting it would turn a
// wrong key (or a stale CDN blob) into a valid-looking but corrupt file.
func decryptAES128ECB(ciphertext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("new aes cipher: %w", err)
	}

	bs := block.BlockSize()
	if len(ciphertext) == 0 || len(ciphertext)%bs != 0 {
		return nil, fmt.Errorf("ciphertext length %d is not a multiple of block size %d", len(ciphertext), bs)
	}

	plaintext := make([]byte, len(ciphertext))
	for i := 0; i < len(ciphertext); i += bs {
		block.Decrypt(plaintext[i:i+bs], ciphertext[i:i+bs])
	}

	// Remove PKCS#7 padding.
	padLen := int(plaintext[len(plaintext)-1])
	if padLen == 0 || padLen > bs || padLen > len(plaintext) {
		return nil, fmt.Errorf("invalid PKCS#7 padding length %d", padLen)
	}
	for i := 0; i < padLen; i++ {
		if plaintext[len(plaintext)-1-i] != byte(padLen) {
			return nil, fmt.Errorf("invalid PKCS#7 padding")
		}
	}
	plaintext = plaintext[:len(plaintext)-padLen]

	return plaintext, nil
}
