package storage

// PreviewStats is the local, path-free view of the preview pipeline. It is
// deliberately composed of queue sizes and monotonic counters so the desktop
// can tell whether visible rows are being promoted and whether cache hits are
// replacing repeat decoding.
type PreviewStats struct {
	High       int   `json:"high"`
	Low        int   `json:"low"`
	Active     int   `json:"active"`
	TilesBuilt int64 `json:"tiles_built"`
	CacheHits  int64 `json:"cache_hits"`
	Failures   int64 `json:"failures"`
	Coalesced  int64 `json:"coalesced"`
}

// PreviewStats returns one consistent snapshot for /api/diagnostics. The
// caller never receives source paths, IDs or cached file names.
func (s *Store) PreviewStats() PreviewStats {
	if s == nil {
		return PreviewStats{}
	}
	out := PreviewStats{
		TilesBuilt: s.tilesBuilt.Load(),
		CacheHits:  s.tileCacheHits.Load(),
		Failures:   s.tileFailures.Load(),
		Coalesced:  s.tileCoalesced.Load(),
	}
	if s.prewarm != nil {
		out.High, out.Low, out.Active = s.prewarm.queueStats()
	}
	return out
}
