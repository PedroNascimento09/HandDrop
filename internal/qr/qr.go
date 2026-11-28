package qr

import qrcode "github.com/skip2/go-qrcode"

func PNG(content string, size int) ([]byte, error) {
	if size < 64 {
		size = 64
	}
	return qrcode.Encode(content, qrcode.Medium, size)
}

// Text draws a QR code with Unicode blocks for the terminal banner. The
// colors are inverted for the dark terminal most people run.
func Text(content string) (string, error) {
	code, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", err
	}
	return code.ToSmallString(true), nil
}
