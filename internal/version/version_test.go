package version

import "testing"

func TestLocalBuildIsTheDefault(t *testing.T) {
	previous := Channel
	t.Cleanup(func() { Channel = previous })

	Channel = ""
	if !IsLocal() {
		t.Fatal("an unstamped build must count as local")
	}
	Channel = "local"
	if !IsLocal() {
		t.Fatal("a local channel build must count as local")
	}
	Channel = "release"
	if IsLocal() {
		t.Fatal("a release-stamped build must not count as local")
	}
}
