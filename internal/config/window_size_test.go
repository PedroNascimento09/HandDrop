package config

import "testing"

func TestNormalizeKeepsAUsableWindowSize(t *testing.T) {
	cfg := Config{WindowWidth: 1200, WindowHeight: 800, WindowX: -1600, WindowY: 120}.Normalize()
	if cfg.WindowWidth != 1200 || cfg.WindowHeight != 800 || cfg.WindowX != -1600 || cfg.WindowY != 120 {
		t.Fatalf("Normalize changed a usable placement: %dx%d at %d,%d",
			cfg.WindowWidth, cfg.WindowHeight, cfg.WindowX, cfg.WindowY)
	}
}

func TestNormalizeDropsAnImpossibleWindowSize(t *testing.T) {
	for _, cfg := range []Config{
		{WindowWidth: -1, WindowHeight: 800},
		{WindowWidth: 1200, WindowHeight: 20000},
	} {
		if got := cfg.Normalize(); got.WindowWidth != 0 || got.WindowHeight != 0 || got.WindowX != 0 || got.WindowY != 0 {
			t.Errorf("Normalize kept %dx%d at %d,%d", got.WindowWidth, got.WindowHeight, got.WindowX, got.WindowY)
		}
	}
}
