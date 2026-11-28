// Package appui is the desktop window: a Win32 window painted with GDI. It
// talks to the running server over loopback, the same endpoints the browser
// UI uses, so the app needs no renderer engine of its own.
package appui

import (
	"fmt"
	"time"
)

// clock is the app's time source. Tests pin it so two frames of the same state
// are comparable pixel for pixel; nothing else in the app writes it.
var clock = time.Now

// humanSize renders a byte count the way the rest of the app does.
func humanSize(bytes int64) string {
	switch {
	case bytes <= 0:
		return "0 B"
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	case bytes < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1024*1024*1024))
	}
}

// shortenMiddle keeps both ends of a path, which is the part that identifies
// it: "C:\Users\ana\Pictures\…\2026-11-28". It never returns more than width
// cells for the given pixel budget estimator.
func shortenMiddle(text string, max int) string {
	runes := []rune(text)
	if max <= 0 || len(runes) <= max {
		return text
	}
	if max < 5 {
		return string(runes[len(runes)-max:])
	}
	keep := (max - 1) / 2
	return string(runes[:keep]) + "…" + string(runes[len(runes)-(max-1-keep):])
}

// ago says how long ago something happened, in the words the window shows.
func ago(when time.Time) string {
	if when.IsZero() {
		return "never"
	}
	delta := clock().Sub(when)
	switch {
	case delta < time.Minute:
		return "just now"
	case delta < time.Hour:
		return fmt.Sprintf("%d min ago", int(delta.Minutes()))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(delta.Hours()))
	default:
		return fmt.Sprintf("%d d ago", int(delta.Hours()/24))
	}
}

// plural picks the singular or plural word for a count.
func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}
