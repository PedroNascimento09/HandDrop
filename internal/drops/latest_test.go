package drops

import (
	"testing"
	"time"
)

// Opening a batch moves its deadline two hours ahead, so ordering the window's
// batch by that deadline answered with the old batch instead of the screenshot
// that had just been sent. Latest must follow creation order.
func TestLatestPrefersTheNewestBatchOverAnOpenedOne(t *testing.T) {
	store := New(time.Minute)

	store.Add("old", []File{file("first.png")})
	if _, ok := store.Open("old"); !ok {
		t.Fatal("the batch should open")
	}
	store.Add("new", []File{file("second.png")})

	drop, ok := store.Latest()
	if !ok {
		t.Fatal("Latest found no live batch")
	}
	if drop.ID != "new" {
		t.Fatalf("Latest returned %q; want \"new\", the batch created last", drop.ID)
	}
}
