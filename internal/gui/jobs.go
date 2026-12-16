package gui

import (
	"context"
	"errors"
	"sync"
)

// Job is one long-running action (setup, start, install...) with a live log.
type Job struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	State string `json:"state"` // running | done | error | cancelled
	Err   string `json:"error,omitempty"`

	cancel context.CancelFunc
	log    []byte
}

// Jobs runs at most one Job at a time and captures everything printed through
// ui.Out into the running job's log.
type Jobs struct {
	mu  sync.Mutex
	seq int
	cur *Job
}

// Write implements io.Writer for ui.Out.
func (j *Jobs) Write(b []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cur != nil && j.cur.State == "running" {
		j.cur.log = append(j.cur.log, b...)
	}
	return len(b), nil
}

var errBusy = errors.New("another task is already running")

// Start runs fn in the background.
func (j *Jobs) Start(parent context.Context, title string, fn func(ctx context.Context) error) (*Job, error) {
	j.mu.Lock()
	if j.cur != nil && j.cur.State == "running" {
		j.mu.Unlock()
		return nil, errBusy
	}
	ctx, cancel := context.WithCancel(parent)
	j.seq++
	job := &Job{ID: j.seq, Title: title, State: "running", cancel: cancel}
	j.cur = job
	j.mu.Unlock()

	go func() {
		err := fn(ctx)
		j.mu.Lock()
		defer j.mu.Unlock()
		switch {
		case ctx.Err() != nil:
			job.State, job.Err = "cancelled", "Cancelled"
		case err != nil:
			job.State, job.Err = "error", err.Error()
		default:
			job.State = "done"
		}
		cancel()
	}()
	return job, nil
}

// Busy reports whether a job is running.
func (j *Jobs) Busy() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cur != nil && j.cur.State == "running"
}

// Cancel stops the running job.
func (j *Jobs) Cancel() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cur != nil && j.cur.State == "running" {
		j.cur.cancel()
	}
}

// Snapshot is the JSON view of the current job.
type Snapshot struct {
	Job  *Job   `json:"job"`
	Log  string `json:"log"`
	Next int    `json:"next"`
}

// Snapshot returns the current job with its log from offset since.
func (j *Jobs) Snapshot(since int) Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cur == nil {
		return Snapshot{}
	}
	cp := *j.cur
	if since < 0 || since > len(j.cur.log) {
		since = 0
	}
	return Snapshot{Job: &cp, Log: string(j.cur.log[since:]), Next: len(j.cur.log)}
}
