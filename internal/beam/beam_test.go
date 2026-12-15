package beam

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPairingAndKnownSurviveAReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beam.json")
	store, err := Open(path, 24*time.Hour)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	id := store.ID()
	if id == "" {
		t.Fatal("store has no id")
	}
	token, err := store.Issue("sender-1", "Office PC")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !store.Validate("sender-1", token) {
		t.Fatal("fresh token did not validate")
	}
	if store.Validate("sender-1", "wrong") {
		t.Fatal("wrong token validated")
	}
	if err := store.Remember("peer-1", "Home PC", "http://192.168.1.9:8778/", "peer-token"); err != nil {
		t.Fatalf("remember: %v", err)
	}

	reopened, err := Open(path, 24*time.Hour)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.ID() != id {
		t.Fatalf("id changed after reopen: %q != %q", reopened.ID(), id)
	}
	if !reopened.Validate("sender-1", token) {
		t.Fatal("pairing did not survive reopen")
	}
	known, ok := reopened.Known("peer-1")
	if !ok || known.Token != "peer-token" || known.URL != "http://192.168.1.9:8778" {
		t.Fatalf("known pair lost: %+v ok=%v", known, ok)
	}
}

func TestOfferLifecycle(t *testing.T) {
	store, _ := Open("", time.Minute)
	files := []File{{Name: "a.jpg", Size: 10}, {Name: "b.jpg", Size: 20}}

	offer, secret, ok := store.Create("sender", "Laptop", files, false, 30)
	if !ok || offer.State != StatePending {
		t.Fatalf("create: %+v ok=%v", offer, ok)
	}
	if _, ok := store.Authorize(offer.ID, secret); ok {
		t.Fatal("a pending offer accepted an upload")
	}
	accepted, ok := store.Accept(offer.ID)
	if !ok || accepted.State != StateAccepted {
		t.Fatalf("accept: %+v", accepted)
	}
	if _, ok := store.Authorize(offer.ID, secret); !ok {
		t.Fatal("accepted offer refused the upload secret")
	}
	if _, ok := store.Authorize(offer.ID, "wrong"); ok {
		t.Fatal("wrong secret authorised")
	}
	other, otherSecret, ok := store.Create("sender", "Laptop", files, false, 30)
	if !ok {
		t.Fatal("second create failed")
	}
	if !store.Refuse(other.ID) {
		t.Fatal("refuse failed")
	}
	if _, ok := store.Authorize(other.ID, otherSecret); ok {
		t.Fatal("refused offer still authorised uploads")
	}
}
