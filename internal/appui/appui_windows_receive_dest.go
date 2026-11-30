//go:build windows

package appui

import (
	"os"
	"strings"
	"sync"
)

// folderTrail renders a save destination the way the receive card shows it:
// a short trail that stays readable at a glance, never the whole path. The
// exact path is painted underneath it, so this line may abbreviate; it must
// not invent folders. Paths under the user's home drop the drive and the
// account name, which are the two parts nobody needs to read twice.
func folderTrail(path, home string) string {
	cleaned := strings.ReplaceAll(strings.TrimRight(strings.TrimSpace(path), `\/`), "/", `\`)
	if cleaned == "" {
		return ""
	}
	home = strings.ReplaceAll(strings.TrimRight(strings.TrimSpace(home), `\/`), "/", `\`)

	if home != "" && strings.EqualFold(cleaned, home) {
		return "Home"
	}
	if home != "" && len(cleaned) > len(home) && cleaned[len(home)] == '\\' &&
		strings.EqualFold(cleaned[:len(home)], home) {
		rest := strings.Trim(cleaned[len(home)+1:], `\`)
		if rest == "" {
			return "Home"
		}
		return "Home › " + trailTail(strings.Split(rest, `\`))
	}

	parts := strings.Split(strings.Trim(cleaned, `\`), `\`)
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	head := parts[0]
	if len(parts) == 1 {
		return head
	}
	return head + " › " + trailTail(parts[1:])
}

// trailTail keeps at most two folders and says that something was left out.
// The last folder always survives: it is the one the photos land in, and the
// card only has room for a single line.
func trailTail(parts []string) string {
	if len(parts) > 2 {
		return "… › " + parts[len(parts)-1]
	}
	return strings.Join(parts, " › ")
}

// folderTail keeps the end of a path, which is the part that names the folder.
// The head of a Windows path is the same for most people, so cutting there
// keeps the line useful at any width.
func folderTail(path string, max int) string {
	trimmed := strings.TrimSpace(path)
	runes := []rune(trimmed)
	if max < 4 || len(runes) <= max {
		return trimmed
	}
	return "…" + string(runes[len(runes)-max+1:])
}

var (
	homeOnce sync.Once
	homePath string
)

// homeFolder is the account folder, resolved once: every painted frame asks for
// it and the answer cannot change while the window is open.
func homeFolder() string {
	homeOnce.Do(func() {
		if home, err := os.UserHomeDir(); err == nil {
			homePath = home
		}
	})
	return homePath
}

// reviewFolder is the folder the destination card shows: what Change picked,
// or where the card started when nothing has been picked yet.
func reviewFolder(request *request, state snapshot) string {
	if request != nil && request.chosen != "" {
		return request.chosen
	}
	return receiveStartFolder(request, state)
}

// receiveStartFolder is where the destination card starts: the folder the code
// was opened with, then the saved preference, then the send folder.
func receiveStartFolder(request *request, state snapshot) string {
	if request != nil && request.folder != "" {
		return request.folder
	}
	if state.ReceiveFolder != "" {
		return state.ReceiveFolder
	}
	return state.Folder
}
