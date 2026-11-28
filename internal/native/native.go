package native

import "errors"

var ErrUnsupported = errors.New("native tray is not built into this binary")

type Options struct {
	BaseURL       string
	Hotkey        string
	ReceiveHotkey string
	Destination   string

	// loopback is derived from BaseURL by Start: the share-upload route
	// only trusts loopback callers, so the tray must not use the LAN URL.
	//
	//lint:ignore U1000 read only by the native-tagged build
	loopback string
}
