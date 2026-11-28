package qr

import qrcode "github.com/skip2/go-qrcode"

func PNG(content string, size int) ([]byte, error) {
	if size < 64 {
		size = 64
	}
	return qrcode.Encode(content, qrcode.Medium, size)
}
