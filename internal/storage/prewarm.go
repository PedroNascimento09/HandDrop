package storage

import "sync"

// prewarmer is a fixed worker pool with two FIFO priorities. The priority is
// not cosmetic: the desktop promotes the rows it is actually showing, so a
// large received batch fills the visible part of the list first while the
// untouched backlog waits below it. Work already decoding is never queued a
// second time, and Close waits for the active decoders before the caller
// removes the preview directory.
type prewarmer struct {
	mu      sync.Mutex
	work    *sync.Cond
	idle    *sync.Cond
	high    []string
	low     []string
	queued  map[string]bool // true means the path is in the high queue
	running map[string]struct{}
	active  int
	closed  bool
	started bool
	workers int
	prepare func(string)
	done    sync.WaitGroup
}

func newPrewarmer(workers int, prepare func(string)) *prewarmer {
	if workers < 1 {
		workers = 1
	}
	p := &prewarmer{
		queued:  make(map[string]bool),
		running: make(map[string]struct{}),
		workers: workers,
		prepare: prepare,
	}
	p.work = sync.NewCond(&p.mu)
	p.idle = sync.NewCond(&p.mu)
	return p
}

// add never waits for the workers or for disk I/O. The caller is a receive
// handler that has just finished writing the originals; it must be free to
// answer the phone while the preview cache fills in behind it.
func (p *prewarmer) add(paths []string, first bool) {
	if len(paths) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if !p.started {
		p.started = true
		for i := 0; i < p.workers; i++ {
			p.done.Add(1)
			go p.worker()
		}
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		if _, running := p.running[path]; running {
			// A second request for a tile that is already decoding is
			// coalesced onto that one completion.
			continue
		}
		if high, exists := p.queued[path]; exists {
			if first && !high {
				p.removeLowLocked(path)
				p.queued[path] = true
				p.high = append(p.high, path)
			}
			continue
		}
		p.queued[path] = first
		if first {
			p.high = append(p.high, path)
		} else {
			p.low = append(p.low, path)
		}
	}
	p.work.Broadcast()
}

func (p *prewarmer) removeLowLocked(path string) {
	for i, candidate := range p.low {
		if candidate == path {
			copy(p.low[i:], p.low[i+1:])
			p.low = p.low[:len(p.low)-1]
			return
		}
	}
}

func (p *prewarmer) popLocked() string {
	if len(p.high) > 0 {
		path := p.high[0]
		p.high[0] = ""
		p.high = p.high[1:]
		return path
	}
	path := p.low[0]
	p.low[0] = ""
	p.low = p.low[1:]
	return path
}

func (p *prewarmer) worker() {
	defer p.done.Done()
	for {
		p.mu.Lock()
		for len(p.high) == 0 && len(p.low) == 0 && !p.closed {
			p.work.Wait()
		}
		if p.closed {
			p.mu.Unlock()
			return
		}
		path := p.popLocked()
		delete(p.queued, path)
		p.running[path] = struct{}{}
		p.active++
		p.mu.Unlock()

		p.prepare(path)

		p.mu.Lock()
		p.active--
		delete(p.running, path)
		if len(p.high) == 0 && len(p.low) == 0 && p.active == 0 {
			p.idle.Broadcast()
		}
		p.mu.Unlock()
	}
}

// waitIdle is used by tests and by a graceful shutdown path that wants the
// queue completed rather than dropped. The server uses close, which cancels
// queued work and joins the in-flight decoders.
func (p *prewarmer) waitIdle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for !p.closed && (len(p.high) > 0 || len(p.low) > 0 || p.active > 0) {
		p.idle.Wait()
	}
}

func (p *prewarmer) close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		p.high = nil
		p.low = nil
		p.queued = make(map[string]bool)
		p.work.Broadcast()
	}
	started := p.started
	p.mu.Unlock()
	if started {
		p.done.Wait()
	}
}

// stats exposes the invariants to tests without leaking the slices.
func (p *prewarmer) stats() (queued, active int, closed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.high) + len(p.low), p.active, p.closed
}

// queueStats separates the two priorities for the local diagnostics view.
// The slices are read under the same lock as the workers, so the numbers are
// a consistent snapshot rather than two racing reads.
func (p *prewarmer) queueStats() (high, low, active int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.high), len(p.low), p.active
}
