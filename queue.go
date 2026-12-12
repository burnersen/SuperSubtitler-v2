// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The queue of the web page: files wait, one is worked on at a time (the
// speech engine already uses every core), the rest of the list shows what
// became of the others. The page asks for the list every second. The list
// is kept in a file (queue.json): after a restart of the program or the
// computer, what waited or ran goes on by itself.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

// Job states, as the page shows them.
const (
	jobWaiting   = "waiting"
	jobRunning   = "running"
	jobDone      = "done"
	jobSkipped   = "skipped" // had subtitles already
	jobFailed    = "failed"
	jobCancelled = "cancelled"
)

// jobOptions are what the user chose for one file on the page.
type jobOptions struct {
	Lang      string  `json:"lang"`               // "" detect
	Translate bool    `json:"translate"`          // subtitles in English
	To        *string `json:"to,omitempty"`       // also in these languages "de,fr"; nil the setting
	FromSub   string  `json:"fromSub,omitempty"`  // translate these subtitles: "#2" or an .srt path
	Keep      *string `json:"keep,omitempty"`     // subtitle tracks of the new video: all, new, "de,en"; nil the setting
	Music     bool    `json:"music,omitempty"`    // music or a concert: hear everything, sung text too
	Format    string  `json:"format,omitempty"`   // mkv, mp4 or srt (only the .srt files); "" the setting
	Other     *bool   `json:"other,omitempty"`    // parts in other languages translated; nil the setting
	Original  *bool   `json:"original,omitempty"` // also a track with every part as heard; nil the setting
	Tracks    []int   `json:"tracks"`             // 1-based; empty: the best of every language
	Model     string  `json:"model"`              // "" the setting
	Force     bool    `json:"force"`              // again, even with results there
}

type webJob struct {
	ID        int        `json:"id"`
	Path      string     `json:"path"`
	Name      string     `json:"name"`
	Folder    string     `json:"folder"`
	State     string     `json:"state"`
	Stage     job.Stage  `json:"stage"`
	Track     int        `json:"track"`
	Tracks    int        `json:"tracks"`
	Audio     int        `json:"audio"`
	Lang      string     `json:"lang"`
	Percent   float64    `json:"percent"`
	Subtitles []string   `json:"subtitles"`
	Texts     []string   `json:"texts"`
	Video     string     `json:"video"`
	Notes     []string   `json:"notes"`
	Error     *apiError  `json:"error,omitempty"`
	Watched   bool       `json:"watched"` // came from the watched folder
	Opts      jobOptions `json:"opts"`
	Added     time.Time  `json:"added"`
	Started   time.Time  `json:"started,omitzero"`
	Ended     time.Time  `json:"ended,omitzero"`
	Resumed   bool       `json:"resumed,omitempty"` // started again after the program was ended

	cancel context.CancelFunc
}

// keepFinished is how many finished jobs the file keeps (the newest).
const keepFinished = 200

type queue struct {
	mu     sync.Mutex
	jobs   []*webJob
	nextID int
	wake   chan struct{}
	file   string // queue.json; "" not kept
	log    *slog.Logger
	// run works on one file; set by the server.
	run func(ctx context.Context, j *webJob, emit func(job.Event)) (*job.Result, error)
}

func newQueue(run func(ctx context.Context, j *webJob, emit func(job.Event)) (*job.Result, error)) *queue {
	return &queue{wake: make(chan struct{}, 1), run: run, log: slog.New(slog.DiscardHandler)}
}

// keep reads the queue of the last run from file and keeps it there from
// now on. A job that ran when the program ended waits again and starts from
// the beginning.
func (q *queue) keep(file string, log *slog.Logger) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.file, q.log = file, log
	data, err := os.ReadFile(file)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn("queue not read", "file", file, "err", err)
		}
		return
	}
	var jobs []*webJob
	if err := json.Unmarshal(data, &jobs); err != nil {
		log.Warn("queue not read", "file", file, "err", err)
		return
	}
	waiting := 0
	for _, j := range jobs {
		if j.State == jobRunning {
			j.State, j.Stage, j.Percent, j.Started, j.Resumed = jobWaiting, "", 0, time.Time{}, true
			j.Opts.Force = true // its first results may be there, half done
		}
		if j.State == jobWaiting {
			waiting++
		}
		q.nextID = max(q.nextID, j.ID)
	}
	q.jobs = jobs
	log.Info("queue read", "jobs", len(jobs), "waiting", waiting)
	q.wakeLocked()
}

// saveLocked writes the queue to its file. Only the newest finished jobs
// are kept. A file that cannot be written costs only the list after a
// restart, so the error goes to the log.
func (q *queue) saveLocked() {
	if q.file == "" {
		return
	}
	finished := 0
	for i := len(q.jobs) - 1; i >= 0; i-- {
		if j := q.jobs[i]; j.State != jobWaiting && j.State != jobRunning {
			if finished++; finished > keepFinished {
				q.jobs = append(q.jobs[:i], q.jobs[i+1:]...)
			}
		}
	}
	data, err := json.MarshalIndent(q.jobs, "", "  ")
	if err == nil {
		err = writeFileAtomic(q.file, data, 0o600)
	}
	if err != nil {
		q.log.Warn("queue not saved", "file", q.file, "err", err)
	}
}

func (q *queue) wakeLocked() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// add puts files at the end of the queue. A file that waits or runs already
// is not added twice. It returns how many were added.
func (q *queue) add(paths []string, opts jobOptions, watched bool) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, p := range paths {
		if q.activeLocked(p) {
			continue
		}
		q.nextID++
		q.jobs = append(q.jobs, &webJob{
			ID: q.nextID, Path: p, Name: filepath.Base(p), Folder: filepath.Dir(p), State: jobWaiting,
			Watched: watched, Opts: opts, Added: time.Now(),
		})
		n++
	}
	if n > 0 {
		q.saveLocked()
		q.wakeLocked()
	}
	return n
}

func (q *queue) activeLocked(path string) bool {
	for _, j := range q.jobs {
		if j.Path == path && (j.State == jobWaiting || j.State == jobRunning) {
			return true
		}
	}
	return false
}

// known tells whether path was in the queue during this run (any state).
func (q *queue) known(path string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.Path == path {
			return true
		}
	}
	return false
}

// list is a copy of the queue for the page.
func (q *queue) list() []webJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]webJob, 0, len(q.jobs))
	for _, j := range q.jobs {
		c := *j
		c.cancel = nil
		out = append(out, c)
	}
	return out
}

// cancel stops a running job or takes a waiting one off the list.
func (q *queue) cancelJob(id int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.ID != id {
			continue
		}
		switch j.State {
		case jobWaiting:
			j.State, j.Ended = jobCancelled, time.Now()
			q.saveLocked()
		case jobRunning:
			if j.cancel != nil {
				j.cancel()
			}
		default:
			return false
		}
		return true
	}
	return false
}

// retry puts a finished job back into the queue, done again from the start.
func (q *queue) retry(id int) bool {
	q.mu.Lock()
	var path string
	var opts jobOptions
	for _, j := range q.jobs {
		if j.ID == id && j.State != jobWaiting && j.State != jobRunning {
			path, opts = j.Path, j.Opts
		}
	}
	q.mu.Unlock()
	if path == "" {
		return false
	}
	opts.Force = true
	return q.add([]string{path}, opts, false) > 0
}

// clear removes every finished job from the list.
func (q *queue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	keep := q.jobs[:0]
	for _, j := range q.jobs {
		if j.State == jobWaiting || j.State == jobRunning {
			keep = append(keep, j)
		}
	}
	q.jobs = keep
	q.saveLocked()
}

// busy tells whether a job waits or runs.
func (q *queue) busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.State == jobWaiting || j.State == jobRunning {
			return true
		}
	}
	return false
}

func (q *queue) next(ctx context.Context) (*webJob, context.Context) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.State == jobWaiting {
			jctx, cancel := context.WithCancel(ctx)
			j.State, j.Started, j.cancel = jobRunning, time.Now(), cancel
			j.Stage, j.Percent = job.StagePrepare, 0
			q.saveLocked()
			return j, jctx
		}
	}
	return nil, nil
}

// work is the worker: one job after the other until ctx ends.
func (q *queue) work(ctx context.Context) {
	for {
		j, jctx := q.next(ctx)
		if j == nil {
			select {
			case <-ctx.Done():
				return
			case <-q.wake:
				continue
			}
		}
		res, err := q.run(jctx, j, func(e job.Event) {
			q.mu.Lock()
			j.Stage, j.Track, j.Tracks, j.Audio, j.Lang, j.Percent = e.Stage, e.Track, e.Tracks, e.Audio, e.Lang, e.Percent
			q.mu.Unlock()
		})
		cancelled := jctx.Err() != nil
		q.mu.Lock()
		j.cancel()
		j.cancel = nil
		j.Ended = time.Now()
		switch {
		case cancelled && ctx.Err() != nil:
			// The program ends: the job waits in the file and starts
			// again with the next start.
			j.State, j.Started, j.Ended, j.Resumed, j.Opts.Force = jobWaiting, time.Time{}, time.Time{}, true, true
		case cancelled:
			j.State = jobCancelled
		case err != nil:
			j.State, j.Error = jobFailed, toAPIError(err)
		case res.Skipped:
			j.State, j.Subtitles = jobSkipped, res.Subtitles
		default:
			j.State, j.Subtitles, j.Texts, j.Video, j.Notes, j.Percent = jobDone, res.Subtitles, res.Texts, res.Video, res.Notes, 100
		}
		q.saveLocked()
		q.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
	}
}

// apiError is an error as the page shows it: what happened, what to do.
type apiError struct {
	Msg  string `json:"msg"`
	Hint string `json:"hint,omitempty"`
}

func toAPIError(err error) *apiError {
	var ue *UserError
	if errors.As(err, &ue) {
		return &apiError{Msg: ue.Msg, Hint: ue.Hint}
	}
	return &apiError{Msg: err.Error(), Hint: "The log file has the details."}
}
