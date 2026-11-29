package storage

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPrewarmLimitsWorkersAndDeduplicates(t *testing.T) {
	var mu sync.Mutex
	processed := make(map[string]bool)
	active, maxActive := 0, 0
	done := make(chan string, 40)
	p := newPrewarmer(3, func(path string) {
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		time.Sleep(2 * time.Millisecond)
		done <- path
		mu.Lock()
		processed[path] = true
		active--
		mu.Unlock()
	})

	paths := make([]string, 0, 40)
	for i := 0; i < 30; i++ {
		paths = append(paths, time.Now().Add(time.Duration(i)).Format(time.RFC3339Nano))
	}
	// Duplicate additions must not create duplicate decode jobs.
	paths = append(paths, paths[0], paths[1], paths[2])
	start := time.Now()
	p.add(paths, false)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("enqueue blocked for %v", elapsed)
	}
	p.waitIdle()

	mu.Lock()
	count, peak := len(processed), maxActive
	mu.Unlock()
	if count != 30 {
		t.Fatalf("processed %d unique paths, want 30", count)
	}
	if peak > 3 {
		t.Fatalf("concurrency peaked at %d, limit is 3", peak)
	}
	if peak < 2 {
		t.Fatalf("concurrency never used the pool: peak %d", peak)
	}
	for i := 0; i < 30; i++ {
		select {
		case <-done:
		default:
			t.Fatalf("work item %d never reached the hook", i)
		}
	}

	p.close()
	queued, active, closed := p.stats()
	if queued != 0 || active != 0 || !closed {
		t.Fatalf("after close: queued=%d active=%d closed=%v", queued, active, closed)
	}
}

func TestPrewarmShutdownDropsQueuedWorkAndJoinsActiveWorkers(t *testing.T) {
	started := make(chan struct{}, 8)
	release := make(chan struct{})
	var mu sync.Mutex
	prepared := 0
	p := newPrewarmer(2, func(path string) {
		started <- struct{}{}
		<-release
		mu.Lock()
		prepared++
		mu.Unlock()
	})
	paths := make([]string, 0, 20)
	for i := 0; i < 20; i++ {
		paths = append(paths, time.Now().Add(time.Duration(i)).Format(time.RFC3339Nano))
	}
	p.add(paths, false)
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("workers did not start")
		}
	}

	closed := make(chan struct{})
	go func() {
		p.close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("close returned while workers were still decoding")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close did not join the workers")
	}
	mu.Lock()
	doneCount := prepared
	mu.Unlock()
	if doneCount != 2 {
		t.Fatalf("prepared %d paths after shutdown, want only the two in-flight", doneCount)
	}
	queued, active, wasClosed := p.stats()
	if queued != 0 || active != 0 || !wasClosed {
		t.Fatalf("after shutdown: queued=%d active=%d closed=%v", queued, active, wasClosed)
	}
	p.add([]string{"after-close"}, false)
	if queued, _, _ := p.stats(); queued != 0 {
		t.Fatalf("add after close queued %d items", queued)
	}
}

func TestPrewarmVisiblePriorityIsDeterministic(t *testing.T) {
	var mu sync.Mutex
	var order []string
	calls := 0
	firstStarted := make(chan struct{})
	release := make(chan struct{})
	p := newPrewarmer(1, func(path string) {
		mu.Lock()
		calls++
		n := calls
		order = append(order, path)
		mu.Unlock()
		if n == 1 {
			close(firstStarted)
			<-release
		}
	})

	p.add([]string{"backlog-1"}, false)
	<-firstStarted
	p.add([]string{"backlog-2", "backlog-3"}, false)
	p.add([]string{"visible-1", "visible-2", "visible-3"}, true)
	close(release)
	p.waitIdle()
	p.close()

	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	want := []string{"backlog-1", "visible-1", "visible-2", "visible-3", "backlog-2", "backlog-3"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("prepare order = %v, want %v", got, want)
	}
}

func TestPrewarmPromotesQueuedBacklogWithoutReorderingIt(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var order []string
	calls := 0
	p := newPrewarmer(1, func(path string) {
		mu.Lock()
		calls++
		n := calls
		order = append(order, path)
		mu.Unlock()
		if n == 1 {
			close(started)
			<-release
		}
	})

	p.add([]string{"backlog-1"}, false)
	<-started
	p.add([]string{"backlog-2", "backlog-3"}, false)
	p.add([]string{"backlog-3"}, true)
	close(release)
	p.waitIdle()
	p.close()

	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	want := []string{"backlog-1", "backlog-3", "backlog-2"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("promotion order = %v, want %v", got, want)
	}
}

func TestPrewarmActiveWorkIsNotQueuedAgain(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	prepared := 0
	p := newPrewarmer(4, func(path string) {
		mu.Lock()
		prepared++
		first := prepared == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
		}
		if path != "same.png" {
			t.Errorf("unexpected prepare path %q", path)
		}
	})

	p.add([]string{"same.png"}, false)
	<-started
	for i := 0; i < 100; i++ {
		p.add([]string{"same.png"}, i%2 == 0)
	}
	close(release)
	p.waitIdle()
	p.close()

	mu.Lock()
	count := prepared
	mu.Unlock()
	if count != 1 {
		t.Fatalf("active tile prepared %d times, want 1", count)
	}
}
