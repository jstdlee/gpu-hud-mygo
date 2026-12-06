package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"sync"
	"time"

	"hud/core/hudcore"
)

var errNoHostname = errors.New("remote: snapshot has no hostname")

// Remote sampling runs `ssh <target> ~/bin/hud --sample-once` and decodes
// the Snapshot JSON the remote prints — the same struct the local core
// fills, so a remote host needs no bespoke parsing. Each enabled remote
// gets one worker goroutine; the ssh process is used and discarded, no
// persistent connections.
const (
	remotePoll      = 2 * time.Second // cadence per remote host
	remoteTimeout   = 5 * time.Second // hard cap on one ssh round trip
	remoteOfflineAt = 2               // consecutive failures before offline
	supervisorTick  = time.Second     // config resync cadence
)

// remoteWorker is one host's sampling goroutine.
type remoteWorker struct {
	stop chan struct{}
	done chan struct{}
}

// remoteSupervisor keeps a.hosts in step with cfg.remotes: every enabled
// entry gets a hostState and a worker goroutine, removed or disabled
// entries lose both. Workers never outlive their host.
func (a *app) remoteSupervisor() {
	var (
		mu      sync.Mutex
		workers = map[string]*remoteWorker{}
		exiting = map[string]*remoteWorker{} // stopped, not yet exited
	)
	for {
		a.mu.Lock()
		want := map[string]bool{}
		for _, r := range a.cfg.remotes {
			if r.enabled {
				want[r.name] = true
			}
		}
		// Drop hosts (and workers) whose remote is gone or disabled.
		kept := []*hostState{a.hosts[0]}
		for _, h := range a.hosts[1:] {
			if !want[h.target] {
				mu.Lock()
				if w, ok := workers[h.target]; ok {
					close(w.stop)
					exiting[h.target] = w
					delete(workers, h.target)
				}
				mu.Unlock()
				continue
			}
			kept = append(kept, h)
		}
		// Append newly enabled remotes in config order.
		for _, r := range a.cfg.remotes {
			if !r.enabled {
				continue
			}
			found := false
			for _, h := range kept {
				if h.target == r.name {
					found = true
					break
				}
			}
			if !found {
				kept = append(kept, &hostState{target: r.name})
			}
		}
		if a.selectedHost >= len(kept) {
			a.selectedHost = 0
		}
		a.hosts = kept
		a.mu.Unlock()

		// Reap workers that exited, then start the missing ones.
		mu.Lock()
		for t, w := range exiting {
			select {
			case <-w.done:
				delete(exiting, t)
			default:
			}
		}
		for t := range want {
			if _, running := workers[t]; running {
				continue
			}
			if _, exitingNow := exiting[t]; exitingNow {
				continue // previous worker still exiting; it will be reaped
			}
			w := &remoteWorker{stop: make(chan struct{}), done: make(chan struct{})}
			workers[t] = w
			go a.remoteSample(t, w)
		}
		mu.Unlock()

		time.Sleep(supervisorTick)
	}
}

// remoteSample polls one remote host every remotePoll until stopped.
func (a *app) remoteSample(target string, w *remoteWorker) {
	defer close(w.done)
	t := time.NewTicker(remotePoll)
	defer t.Stop()
	for {
		a.mu.Lock()
		var h *hostState
		for _, x := range a.hosts {
			if x.target == target {
				h = x
				break
			}
		}
		a.mu.Unlock()
		if h == nil {
			return // host removed by the supervisor
		}

		snap, err := fetchRemote(target)
		a.mu.Lock()
		if err != nil {
			h.fails++
			h.err = err.Error()
			if h.fails >= remoteOfflineAt {
				h.online = false
			}
		} else {
			h.fails = 0
			h.err = ""
			h.online = true
			a.pushLocked(h, snap)
			h.snap = snap
		}
		a.mu.Unlock()

		select {
		case <-w.stop:
			return
		case <-t.C:
		}
	}
}

// fetchRemote runs `hud --sample-once` on the remote host and decodes
// its Snapshot JSON.
func fetchRemote(target string) (*hudcore.Snapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ssh",
		"-o", "ConnectTimeout=3", "-o", "BatchMode=yes",
		target, "~/bin/hud --sample-once").Output()
	if err != nil {
		return nil, err
	}
	var s hudcore.Snapshot
	if err := json.Unmarshal(out, &s); err != nil {
		return nil, err
	}
	if s.Hostname == "" {
		return nil, errNoHostname
	}
	return &s, nil
}
