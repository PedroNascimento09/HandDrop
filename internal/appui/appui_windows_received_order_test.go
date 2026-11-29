//go:build windows

package appui

import (
	"fmt"
	"testing"
)

func TestReceivedThumbOrderFollowsDirectionAndSelection(t *testing.T) {
	steps := []struct {
		name      string
		total     int
		selected  int
		offset    int
		visible   int
		margin    int
		direction int8
		want      []int
	}{
		{"top-down", 20, -1, 0, 5, 2, receivedDirectionDown, []int{0, 1, 2, 3, 4, 5, 6}},
		{"top-up", 20, -1, 0, 5, 2, receivedDirectionUp, []int{0, 1, 2, 3, 4, 5, 6}},
		{"middle-down", 20, -1, 8, 4, 2, receivedDirectionDown, []int{8, 9, 10, 11, 12, 13, 7, 6}},
		{"middle-up", 20, -1, 8, 4, 2, receivedDirectionUp, []int{8, 9, 10, 11, 7, 6, 12, 13}},
		{"selected-inside", 20, 9, 8, 4, 2, receivedDirectionDown, []int{9, 8, 10, 11, 12, 13, 7, 6}},
		{"selected-outside", 20, 17, 8, 4, 2, receivedDirectionDown, []int{17, 8, 9, 10, 11, 12, 13, 7, 6}},
		{"short", 3, -1, 0, 5, 2, receivedDirectionDown, []int{0, 1, 2}},
		{"short-selected", 3, 2, 0, 5, 2, receivedDirectionDown, []int{2, 0, 1}},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			got := receivedThumbOrder(step.total, step.selected, step.offset, step.visible, step.margin, step.direction)
			if fmt.Sprint(got) != fmt.Sprint(step.want) {
				t.Fatalf("order = %v, want %v", got, step.want)
			}
			seen := map[int]bool{}
			for _, index := range got {
				if seen[index] {
					t.Fatalf("row %d appears twice in %v", index, got)
				}
				seen[index] = true
			}
		})
	}
}

func TestReceivedShimmerAdvancesOnlyWithVisibleRows(t *testing.T) {
	phase := uint8(0)
	if got := advanceReceivedShimmer(phase, 0); got != 0 {
		t.Fatalf("off-screen shimmer advanced to %d", got)
	}
	for i := 1; i <= shimmerSteps*2; i++ {
		phase = advanceReceivedShimmer(phase, 1)
		if phase == 0 && i%shimmerSteps != 0 {
			t.Fatalf("phase wrapped at step %d", i)
		}
	}
	if phase != 0 {
		t.Fatalf("phase after two cycles = %d, want 0", phase)
	}
}
