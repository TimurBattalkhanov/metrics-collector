// Package sign вычисляет подпись данных.
package sign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// CalcHash возвращает подпись data по алгоритму HMAC-SHA256 с ключом key в кодировке base64.
func CalcHash(key string, data []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(data)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
