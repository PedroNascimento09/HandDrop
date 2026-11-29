// Package connection describes the link between the PC and a phone in terms
// the UI can show without knowing which transport made it.
//
// The LAN and the HandDrop hotspot are implemented today. P2P and relay are
// named here because they are the other paths the UI can describe without
// changing its phase vocabulary; they are not implemented by the server yet.
package connection

// Phase is the part of the hand-off a person can understand.
type Phase string

const (
	// Waiting means the code is on screen but no phone has opened it yet.
	Waiting Phase = "waiting"
	// Connected means the phone has opened the code and the two devices have
	// a working path. It deliberately does not promise a particular transport.
	Connected Phase = "connected"
	// Transferring means bytes are moving from the phone to the PC.
	Transferring Phase = "transferring"
	// Ready means the files are on the PC and waiting for Save or Discard.
	Ready Phase = "ready"
	// Handoff means the phone has started saving a PC-to-phone batch. The
	// browser owns the final save, so this is not called complete.
	Handoff Phase = "handoff"
	// Done means the hand-off reached its final state: the PC committed a
	// received batch, or the phone acknowledged a delivered PC-to-phone batch.
	Done Phase = "done"
)

// Transport names the path carrying the bytes. Local and Hotspot are
// implemented today; P2P and Relay remain reserved vocabulary, not claims that
// those paths exist.
type Transport string

const (
	Local   Transport = "local"
	Hotspot Transport = "hotspot"
	P2P     Transport = "p2p"
	Relay   Transport = "relay"
)

// State is the small, stable payload the window and future clients receive.
// Transport is empty while no phone is connected, because there is no path yet.
type State struct {
	Phase     Phase     `json:"phase"`
	Transport Transport `json:"transport,omitempty"`
}

func state(phase Phase, transport Transport) State {
	if phase == Waiting {
		return State{Phase: phase}
	}
	if transport != Hotspot && transport != P2P && transport != Relay {
		transport = Local
	}
	return State{Phase: phase, Transport: transport}
}

// Drop projects the PC-to-phone batch state. A claim means the phone has
// started its save flow; it does not mean the download has finished.
func Drop(scanned bool, claims int) State {
	return DropWith(Local, scanned, claims)
}

// DropWith is Drop with the path that actually carried the phone request. A
// phone on the HandDrop hotspot must say so instead of being mislabelled as an
// ordinary LAN client.
func DropWith(transport Transport, scanned bool, claims int) State {
	return DropWithDone(transport, scanned, claims, false)
}

// DropWithDone is DropWith plus the phone's delivery acknowledgement. The
// acknowledgement is sent only after the download has started, the share
// sheet finished, or the gallery received the full-size files.
func DropWithDone(transport Transport, scanned bool, claims int, done bool) State {
	switch {
	case done:
		return state(Done, transport)
	case claims > 0:
		return state(Handoff, transport)
	case scanned:
		return state(Connected, transport)
	default:
		return state(Waiting, transport)
	}
}

// Receive projects the phone-to-PC code state. The PC knows the bytes landed,
// so Ready is a stronger statement than the phone-side Handoff.
func Receive(scanned, sending, used, committed bool) State {
	return ReceiveWith(Local, scanned, sending, used, committed)
}

// ReceiveWith is Receive with the path that carried the phone request.
func ReceiveWith(transport Transport, scanned, sending, used, committed bool) State {
	switch {
	case used && committed:
		return state(Done, transport)
	case used:
		return state(Ready, transport)
	case sending:
		return state(Transferring, transport)
	case scanned:
		return state(Connected, transport)
	default:
		return state(Waiting, transport)
	}
}
