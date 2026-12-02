package inbox

import (
	"testing"
	"time"
)

func TestAddReturnsAUnguessableLiveCode(t *testing.T) {
	store := New(time.Minute)

	request, ok := store.Add()
	if !ok {
		t.Fatal("could not allocate a code")
	}
	if len(request.ID) < 20 {
		t.Fatalf("code is too short: %q", request.ID)
	}
	if request.Used || request.Sending {
		t.Fatalf("a fresh request must be open: %+v", request)
	}
	if left := time.Until(request.ExpiresAt); left < 50*time.Second || left > time.Minute {
		t.Fatalf("unexpected deadline: %s", left)
	}

	again, ok := store.Add()
	if !ok || again.ID == request.ID {
		t.Fatal("two receive codes must be different")
	}
	if store.Len() != 2 {
		t.Fatalf("expected two live codes, got %d", store.Len())
	}
}

func TestBeginFinishSpendsTheCodeOnce(t *testing.T) {
	store := New(time.Minute)
	request, _ := store.Add()

	if _, ok := store.Begin(request.ID); !ok {
		t.Fatal("first upload must be allowed")
	}
	if _, ok := store.Begin(request.ID); ok {
		t.Fatal("a code cannot be used by two uploads at once")
	}

	files := []File{{Name: "IMG_1.png", Size: 12, Type: "image/png", Path: `C:\pics\IMG_1.png`}}
	finished, ok := store.Finish(request.ID, files, 1)
	if !ok {
		t.Fatal("finish failed")
	}
	if !finished.Used || finished.Sending || finished.Count != 1 || len(finished.Files) != 1 {
		t.Fatalf("unexpected finished request: %+v", finished)
	}

	if _, ok := store.Begin(request.ID); ok {
		t.Fatal("a spent code must not accept another upload")
	}
	if _, ok := store.Finish(request.ID, files, 1); ok {
		t.Fatal("a code can only finish once")
	}

	stored, ok := store.Get(request.ID)
	if !ok || !stored.Used || stored.Count != 1 {
		t.Fatalf("finished request disappears too early: %+v", stored)
	}
	if len(stored.Files) != 1 || stored.Files[0].Path != `C:\pics\IMG_1.png` {
		t.Fatalf("the local path must survive the store: %+v", stored.Files)
	}
}

func TestReopenLetsThePhoneRetryAfterAnEmptyUpload(t *testing.T) {
	store := New(time.Minute)
	request, _ := store.Add()

	if _, ok := store.Begin(request.ID); !ok {
		t.Fatal("begin failed")
	}
	store.Reopen(request.ID)

	if _, ok := store.Begin(request.ID); !ok {
		t.Fatal("a failed upload must not burn the code")
	}
	store.Finish(request.ID, nil, 0)
	store.Reopen(request.ID)
	if _, ok := store.Begin(request.ID); ok {
		t.Fatal("reopen must not revive a spent code")
	}
}

func TestRemoveKillsTheCodeImmediately(t *testing.T) {
	store := New(time.Minute)
	request, _ := store.Add()

	if _, ok := store.Remove(request.ID); !ok {
		t.Fatal("remove failed")
	}
	if _, ok := store.Get(request.ID); ok {
		t.Fatal("removed code still answers")
	}
	if _, ok := store.Remove(request.ID); ok {
		t.Fatal("removing twice should report nothing")
	}
}

func TestExpiryAndClear(t *testing.T) {
	store := New(5 * time.Millisecond)
	request, _ := store.Add()
	time.Sleep(12 * time.Millisecond)

	if _, ok := store.Get(request.ID); ok {
		t.Fatal("expired code still answers")
	}
	if _, ok := store.Begin(request.ID); ok {
		t.Fatal("expired code accepted an upload")
	}
	if expired := store.Expired(); len(expired) != 0 {
		t.Fatalf("expired codes should already be gone, got %d", len(expired))
	}

	other, _ := store.Add()
	if len(store.Clear()) != 1 {
		t.Fatal("clear should return the live requests")
	}
	if _, ok := store.Get(other.ID); ok {
		t.Fatal("clear left a request behind")
	}
	if store.Len() != 0 {
		t.Fatal("store should be empty")
	}
}

func TestAddWithKeepsSaveChoiceAndOpenHasNoVisibleCountdown(t *testing.T) {
	store := New(time.Minute)
	request, ok := store.AddWith(`C:\Fotos`, true)
	if !ok {
		t.Fatal("could not allocate a code")
	}
	if request.Folder != `C:\Fotos` || !request.Zip {
		t.Fatalf("save choice was lost: %+v", request)
	}

	opened, ok := store.Open(request.ID)
	if !ok || !opened.Opened {
		t.Fatalf("open was not recorded: %+v ok=%v", opened, ok)
	}
	if left := time.Until(opened.ExpiresAt); left < 90*time.Minute {
		t.Fatalf("an opened picker should get a quiet grace period, got %s", left)
	}
}

func TestBeginAndLeaseProtectAnActiveTransferFromExpiry(t *testing.T) {
	store := New(5 * time.Millisecond)
	request, _ := store.Add()
	if _, ok := store.Begin(request.ID); !ok {
		t.Fatal("begin failed")
	}
	time.Sleep(12 * time.Millisecond)
	if _, ok := store.Get(request.ID); !ok {
		t.Fatal("an active upload was swept by its QR deadline")
	}
	if expired := store.Expired(); len(expired) != 0 {
		t.Fatalf("active request was reported expired: %+v", expired)
	}
	if !store.Lease(request.ID) {
		t.Fatal("lease failed")
	}
}

func TestBeginExpectedReportsLiveUploadProgress(t *testing.T) {
	store := New(time.Minute)
	request, _ := store.Add()

	if _, ok := store.BeginExpected(request.ID, 3); !ok {
		t.Fatal("begin failed")
	}
	if !store.Progress(request.ID, 1) {
		t.Fatal("progress failed")
	}
	live, ok := store.Get(request.ID)
	if !ok || live.Count != 3 || live.Uploaded != 1 || len(live.Files) != 0 {
		t.Fatalf("live request = %+v", live)
	}
	if !live.Sending {
		t.Fatal("progress must not finish the upload")
	}

	files := []File{{Name: "one.png", Size: 4}}
	finished, ok := store.Finish(request.ID, files, 2)
	if !ok || finished.Count != 2 || finished.Uploaded != 2 || len(finished.Files) != 1 {
		t.Fatalf("finished request = %+v", finished)
	}
	if store.Progress(request.ID, 3) {
		t.Fatal("progress must not change a finished request")
	}
}
