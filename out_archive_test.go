package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixtureOut(t *testing.T, dir, name, data string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertOutputCopy(t *testing.T, root, job, name string) {
	t.Helper()
	src := filepath.Join(job, name)
	dst := filepath.Join(root, outFolder, outName(job, name, 1))
	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("bad copy of %s: %v", src, err)
	}
	x, _ := os.Stat(src)
	y, _ := os.Stat(dst)
	if os.SameFile(x, y) {
		t.Fatal("the destination points to the original")
	}
}

func waitOutScan(t *testing.T, c *outCollector, root string) outStatus {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if s := c.status(root); !s.Scanning {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("collection did not finish")
	return outStatus{}
}

func TestOutArchivePreservesOriginalAndVersions(t *testing.T) {
	root := t.TempDir()
	job := filepath.Join(root, "실험 A")
	name := "step.1.OUT"
	s := fixtureOut(t, job, name, "alpha\r\n\x00")
	before, _ := os.Stat(s)
	first, err := copyOutput(root, s)
	if err != nil || first != "실험 A__step.1.out" {
		t.Fatal(first, err)
	}
	assertOutputCopy(t, root, job, name)
	after, _ := os.Stat(s)
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("original changed")
	}
	if n, err := copyOutput(root, s); err != nil || n != "" {
		t.Fatal("repeat should be a no-op", n, err)
	}
	fixtureOut(t, job, name, "bravo\r\n\x00")
	second, err := copyOutput(root, s)
	if err != nil || second != "실험 A__step.1__2.out" {
		t.Fatal(second, err)
	}
	if n, err := copyOutput(root, s); err != nil || n != "" {
		t.Fatal("already versioned", n, err)
	}
	for file, want := range map[string]string{first: "alpha\r\n\x00", second: "bravo\r\n\x00"} {
		raw, err := os.ReadFile(filepath.Join(root, outFolder, file))
		if err != nil || string(raw) != want {
			t.Fatal(file, err)
		}
	}
	if _, err := copyOutput(root, filepath.Join(root, outFolder, first)); err == nil {
		t.Fatal("recursive archive")
	}
	if _, err := copyOutput(root, fixtureOut(t, job, "input.inp", "keep")); err == nil {
		t.Fatal("accepted a non-OUT file")
	}
}

func TestOutArchiveParallel(t *testing.T) {
	root := t.TempDir()
	job := filepath.Join(root, "batch")
	path := fixtureOut(t, job, "opt.out", strings.Repeat("result", 50000))
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := copyOutput(root, path); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	entries, err := os.ReadDir(filepath.Join(root, outFolder))
	if err != nil || len(entries) != 1 {
		t.Fatal("duplicate copies or leaked partial file", entries, err)
	}
	assertOutputCopy(t, root, job, "opt.out")
}

func TestOutArchiveBackfillAndLiveJob(t *testing.T) {
	root := t.TempDir()
	a := &App{cfg: Config{WorkRoot: root}, token: "test"}
	c := a.outputs()
	done, running := filepath.Join(root, "old"), filepath.Join(root, "active")
	fixtureOut(t, done, "ORCA_Nova_Analysis.txt", "complete")
	fixtureOut(t, done, "opt.out", "first")
	fixtureOut(t, done, "step.gbw", "skip")
	fixtureOut(t, done, "debug.out.bak", "skip")
	fixtureOut(t, root, "manual.out", "loose")
	fixtureOut(t, running, "opt.out", "not closed")
	run := c.startRun(running)
	c.scan(root, true)
	res := waitOutScan(t, c, root)
	if res.Failed != 0 || res.Copied != 1 || res.Skipped != 1 {
		t.Fatal(res)
	}
	call := func(method, path string, auth bool, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path+"?session=test", nil)
		if auth {
			req.Header.Set("X-ORCA-Session", "test")
		}
		w := httptest.NewRecorder()
		a.guard(a.route)(w, req)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	call("POST", "/api/outputs/collect", false, 403)
	call("GET", "/api/outputs/collect", true, 405)
	call("GET", "/api/outputs", false, 200)
	call("POST", "/api/outputs/collect", true, 200)
	res = waitOutScan(t, c, root)
	if res.Copied != 1 || res.Unchanged != 1 || res.Skipped != 1 || res.Failed != 0 {
		t.Fatal(res)
	}
	closed := fixtureOut(t, running, "opt.out", "done")
	run.closedFile(closed)
	assertOutputCopy(t, root, running, "opt.out")
	fixtureOut(t, running, "extra.Out", "other")
	if err := run.finish(); err != nil {
		t.Fatal(err)
	}
	assertOutputCopy(t, root, done, "opt.out")
	assertOutputCopy(t, root, root, "manual.out")
	assertOutputCopy(t, root, running, "extra.Out")
	c.scan(root, false)
	res = waitOutScan(t, c, root)
	entries, err := os.ReadDir(filepath.Join(root, outFolder))
	if err != nil || len(entries) != 4 || res.Copied != 0 || res.Unchanged != 4 {
		t.Fatal(res, entries, err)
	}
}

func TestOutArchiveSingleAndQueue(t *testing.T) {
	q := mockQueue(t)
	root := q.app.cfg.WorkRoot
	entry := &QueueEntry{ID: queueID(), Request: smallReq("single"), Label: "single"}
	if err := q.prepareLocked(entry, q.app.cfg); err != nil {
		t.Fatal(err)
	}
	entry.Job.State = "running"
	q.app.job = entry.Job
	q.app.runJob(context.Background(), q.app.cfg.ORCAExe, entry.Request, entry.Job)
	if entry.Job.State != "completed" {
		t.Fatal(entry.Job.Message)
	}
	for _, f := range []string{"water_opt.out", "triplet.out"} {
		assertOutputCopy(t, root, entry.Job.Folder, f)
	}
	q.Limits = QueueLimits{1, 1, 1024}
	for _, label := range []string{"batch-A", "batch-B"} {
		r := smallReq(label)
		if label == "batch-B" {
			r.Files[2].Content += "# MOCK_FAIL\n"
		}
		addEntry(t, q, r)
	}
	if err := q.action("", "resume"); err != nil {
		t.Fatal(err)
	}
	waitQueue(t, q, func(es []*QueueEntry) bool {
		return es[0].State == "Completed" && es[1].State == "Failed"
	})
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.Jobs {
		for _, f := range []string{"water_opt.out", "triplet.out"} {
			assertOutputCopy(t, root, e.Job.Folder, f)
		}
	}
	files, err := os.ReadDir(filepath.Join(root, outFolder))
	if err != nil || len(files) != 6 {
		t.Fatal(files, err)
	}
}

func TestOutArchiveCopyFailureDoesNotFailJob(t *testing.T) {
	q := mockQueue(t)
	root := q.app.cfg.WorkRoot
	blocked := fixtureOut(t, root, outFolder, "untouched")
	q.Limits = QueueLimits{1, 1, 1024}
	addEntry(t, q, smallReq("blocked"))
	if err := q.action("", "resume"); err != nil {
		t.Fatal(err)
	}
	waitQueue(t, q, func(es []*QueueEntry) bool { return es[0].State == "Completed" })
	b, _ := os.ReadFile(blocked)
	if string(b) != "untouched" || q.app.outputs().status(root).Failed == 0 {
		t.Fatal("lost prior file or suppressed copy failure")
	}
}

func TestOutArchiveRejectsLinks(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	path := fixtureOut(t, filepath.Join(root, "job"), "sample.out", "data")
	if err := os.Symlink(target, filepath.Join(root, outFolder)); err != nil {
		t.Skip("directory symlinks unavailable", err)
	}
	if _, err := copyOutput(root, path); err == nil {
		t.Fatal("followed redirected OUT directory")
	}
	if list, _ := os.ReadDir(target); len(list) != 0 {
		t.Fatal("wrote through redirected folder")
	}
}

func TestOutArchiveStandaloneRunnerIsIsolated(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "HAT_run_1")
	path := fixtureOut(t, folder, "irc.out", "data")
	app := &App{}
	run := app.outputs().startRun(folder)
	run.closedFile(path)
	if err := run.finish(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(folder) {
		t.Fatal("standalone runner modified its parent folder", entries, err)
	}
}
