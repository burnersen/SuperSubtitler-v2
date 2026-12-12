// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

// A job that runs when the program ends waits again after the next start,
// and the waiting ones are still there.
func TestTheQueueGoesOnAfterARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "queue.json")
	started := make(chan string, 4)
	run := func(ctx context.Context, j *webJob, _ func(job.Event)) (*job.Result, error) {
		started <- j.Path
		<-ctx.Done()
		return nil, ctx.Err()
	}
	q := newQueue(run)
	q.keep(file, slog.New(slog.DiscardHandler))
	q.add([]string{"/v/a.mkv", "/v/b.mkv"}, jobOptions{Lang: "de"}, false)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { q.work(ctx); close(done) }()
	if p := <-started; p != "/v/a.mkv" {
		t.Fatalf("first job %s", p)
	}
	stop() // the program ends while a.mkv runs
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker did not end")
	}

	again := newQueue(run)
	again.keep(file, slog.New(slog.DiscardHandler))
	jobs := again.list()
	if len(jobs) != 2 {
		t.Fatalf("%d jobs after the restart, want 2", len(jobs))
	}
	for _, j := range jobs {
		if j.State != jobWaiting || j.Opts.Lang != "de" {
			t.Errorf("%s: state %s, lang %q after the restart", j.Path, j.State, j.Opts.Lang)
		}
	}
	if !jobs[0].Resumed || !jobs[0].Opts.Force || jobs[1].Resumed {
		t.Errorf("only the interrupted job starts again from the beginning: %+v", jobs)
	}
	again.add([]string{"/v/c.mkv"}, jobOptions{}, false)
	if l := again.list(); l[2].ID != 3 {
		t.Errorf("new job got id %d, want 3", l[2].ID)
	}
}
