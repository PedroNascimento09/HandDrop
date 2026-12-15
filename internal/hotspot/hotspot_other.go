//go:build !windows

package hotspot

import "context"

type unavailable struct{}

func New() Controller { return unavailable{} }

func (unavailable) Status(context.Context) (Status, error) {
	return Status{
		Available: false,
		State:     Unavailable,
		Note:      "Direct Wi-Fi is available in the Windows app. Use the same Wi-Fi on both devices here.",
	}, nil
}

func (unavailable) Start(context.Context) (Status, error) {
	status, _ := unavailable{}.Status(context.Background())
	return status, ErrUnavailable
}

func (unavailable) Stop(context.Context) error { return ErrUnavailable }

func (unavailable) IsDirectRequest(string) bool { return false }

// Join and Leave need Windows WLAN tools; other builds can decode an invite
// but cannot connect to its network.
func Join(context.Context, Invite) error {
	return ErrUnavailable
}

func Leave(context.Context, string) error {
	return ErrUnavailable
}
