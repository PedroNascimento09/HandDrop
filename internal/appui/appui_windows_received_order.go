//go:build windows

package appui

const (
	receivedMargin        = 4
	receivedDirectionUp   = int8(-1)
	receivedDirectionDown = int8(1)
)

// receivedThumbOrder is the pure ordering rule for preview work. The selected
// row is always first, then the rows already on screen, then the margin in the
// direction the user is moving. Scrolling down therefore prepares the next
// page before the page above; scrolling up does the reverse. The function only
// touches the window bounds, never the whole list, so it is safe on a list of
// thousands.
func receivedThumbOrder(total, selected, offset, visible, margin int, direction int8) []int {
	if total <= 0 || visible <= 0 {
		return nil
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total-1 {
		offset = total - 1
	}
	if visible > total-offset {
		visible = total - offset
	}
	if margin < 0 {
		margin = 0
	}

	order := make([]int, 0, visible+margin*2+1)
	seen := make(map[int]bool, cap(order))
	add := func(index int) {
		if index < 0 || index >= total || seen[index] {
			return
		}
		seen[index] = true
		order = append(order, index)
	}

	if selected >= 0 && selected < total {
		add(selected)
	}
	for index := offset; index < offset+visible; index++ {
		add(index)
	}

	aheadStart := offset + visible
	aheadEnd := min(total, aheadStart+margin)
	behindStart := max(0, offset-margin)
	if direction < 0 {
		for index := offset - 1; index >= behindStart; index-- {
			add(index)
		}
		for index := aheadStart; index < aheadEnd; index++ {
			add(index)
		}
	} else {
		for index := aheadStart; index < aheadEnd; index++ {
			add(index)
		}
		for index := offset - 1; index >= behindStart; index-- {
			add(index)
		}
	}
	return order
}

// advanceReceivedShimmer advances one phase only when at least one visible
// row is still a shimmer placeholder. Off-screen loading states never drive a
// frame or a timer tick.
func advanceReceivedShimmer(phase uint8, visibleLoading int) uint8 {
	if visibleLoading <= 0 {
		return phase
	}
	return (phase + 1) % shimmerSteps
}
