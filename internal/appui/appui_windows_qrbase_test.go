//go:build windows

package appui

import "testing"

// A direct link changes the address the phone must open. A code cached from
// before the swap would open a network the phone is no longer on, which is the
// exact shape of "works on paper, fails at the client".
func TestSwitchingToADirectLinkRedrawsBothCodes(t *testing.T) {
	w := proofWindow(paneReceive, true)
	w.noteBaseChange("http://192.168.1.24:8778")
	w.qr, w.recvQR = proofQR(), proofQR()
	w.qrFor, w.recvID = "drop1", "req1"

	if w.noteBaseChange("http://192.168.1.24:8778") {
		t.Fatal("the same address invalidated the codes again")
	}
	if w.qr == nil || w.recvQR == nil {
		t.Fatal("an unchanged address dropped a code")
	}

	if !w.noteBaseChange("http://192.168.137.1:8778") {
		t.Fatal("a new address kept codes pointing at the old network")
	}
	if w.qr != nil || w.recvQR != nil || w.qrFor != "" || w.recvID != "" {
		t.Fatal("a new address left a cached code behind")
	}
}
