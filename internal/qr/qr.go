package qr

import qrcode "github.com/skip2/go-qrcode"

func PNG(content string, size int) ([]byte, error) {
	if size < 64 {
		size = 64
	}
	return qrcode.Encode(content, qrcode.Medium, size)
}

// Modules returns the code as a module grid with the quiet zone trimmed away,
// so a renderer that draws with something other than a bitmap (the window
// paints with GDI, the phone draws SVG) can draw the same code.
func Modules(content string) ([][]bool, error) {
	code, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	grid := code.Bitmap()
	const quiet = 4
	size := len(grid) - quiet*2
	if size <= 0 {
		return grid, nil
	}
	trimmed := make([][]bool, size)
	for y := 0; y < size; y++ {
		row := make([]bool, size)
		copy(row, grid[y+quiet][quiet:quiet+size])
		trimmed[y] = row
	}
	return trimmed, nil
}
