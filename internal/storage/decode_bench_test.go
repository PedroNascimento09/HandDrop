package storage

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"testing"
)

// BenchmarkDecodeJPEG12MP is the floor every thumbnail pays before any
// scaling: if this is most of the time, the scaler is not the problem.
func BenchmarkDecodeJPEG12MP(b *testing.B) {
	data := syntheticJPEG(b, 4000, 3000)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		reader := bytes.NewReader(data)
		if _, _, err := image.Decode(reader); err != nil {
			b.Fatal(err)
		}
	}
}
