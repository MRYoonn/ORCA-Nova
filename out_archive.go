package main

import (
	_ "embed"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed assets/out-archive.js
var outArchiveUI []byte

type outStatus struct {
	Path       string `json:"path"`
	Scanning   bool   `json:"scanning"`
	Copied     int    `json:"copied"`
	Unchanged  int    `json:"unchanged"`
	Skipped    int    `json:"skipped"`
	Failed     int    `json:"failed"`
	LastCopy   string `json:"lastCopy"`
	LastError  string `json:"lastError"`
	Scanned    bool   `json:"scanned"`
}

// Shared by the single-job runner and its queue workers. No file I/O while
// holding the queue, job or status lock.
type outCollector struct {
	mu     sync.Mutex
	active map[string]int
	roots  map[string]*outStatus
}

func (a *App) outputs() *outCollector {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A standalone exported HAT bundle also uses runJob, but has neither
	// a desktop working root nor a collector inherited from the queue.
	if a.outbox == nil && a.cfg.WorkRoot != "" {
		a.outbox = &outCollector{active: make(map[string]int), roots: make(map[string]*outStatus)}
	}
	return a.outbox
}

func (c *outCollector) stateLocked(root string) *outStatus {
	if c.roots[root] == nil {
		c.roots[root] = &outStatus{Path: filepath.Join(root, outFolder)}
	}
	return c.roots[root]
}

func (c *outCollector) status(root string) outStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return *c.stateLocked(root)
}

func (c *outCollector) record(root, name string, err error, scan bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.stateLocked(root)
	switch {
	case err != nil:
		s.Failed++
		s.LastError = err.Error()
	case name != "":
		s.LastCopy = name
		if scan {
			s.Copied++
		}
	case scan:
		s.Unchanged++
	}
}

// The per-stage hook covers long workflows promptly. On exit also collect
// auxiliary OUT files and completed stages reused by a retry.
type outputRun struct {
	c      *outCollector
	root   string
	folder string
	closed map[string]bool
	err    error
}

func (c *outCollector) startRun(folder string) *outputRun {
	if c == nil {
		return nil
	}
	folder = filepath.Clean(folder)
	c.mu.Lock()
	c.active[folder]++
	c.mu.Unlock()
	return &outputRun{c: c, root: filepath.Dir(folder), folder: folder, closed: make(map[string]bool)}
}

func (r *outputRun) closedFile(path string) {
	if r == nil {
		return
	}
	r.closed[filepath.Base(path)] = true
	name, err := copyOutput(r.root, path)
	r.c.record(r.root, name, err, false)
	if err != nil {
		r.err = err
	}
}

func (r *outputRun) finish() error {
	if r == nil {
		return nil
	}
	files, err := os.ReadDir(r.folder)
	if err != nil {
		r.c.record(r.root, "", err, false)
		r.err = err
	}
	for _, f := range files {
		if !r.closed[f.Name()] && isOutput(f) {
			r.closedFile(filepath.Join(r.folder, f.Name()))
		}
	}
	r.c.mu.Lock()
	r.c.active[r.folder]--
	if r.c.active[r.folder] == 0 {
		delete(r.c.active, r.folder)
	}
	r.c.mu.Unlock()
	return r.err
}

func isOutput(f os.DirEntry) bool {
	return f.Type().IsRegular() && strings.EqualFold(filepath.Ext(f.Name()), ".out")
}

func (c *outCollector) scanFolder(root, folder string, automatic bool) {
	c.mu.Lock()
	if c.active[folder] != 0 {
		c.stateLocked(root).Skipped++
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	if err := outPlainDir(folder); err != nil {
		c.record(root, "", err, true)
		return
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		c.record(root, "", err, true)
		return
	}
	if automatic {
		// Avoid copying unrelated folders just because they share the configured root.
		recognized := false
		for _, f := range files {
			if f.Type().IsRegular() && (f.Name() == "ORCA_Nova_Analysis.txt" || f.Name() == "FAILURE_ANALYSIS.txt") {
				recognized = true
				break
			}
		}
		if !recognized {
			return
		}
	}
	for _, f := range files {
		if !isOutput(f) {
			continue
		}
		// A new worker may have started between opening and listing the folder.
		c.mu.Lock()
		if c.active[folder] != 0 {
			c.stateLocked(root).Skipped++
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		name, err := copyOutput(root, filepath.Join(folder, f.Name()))
		c.record(root, name, err, true)
	}
}

// Only inspect one level of job directories. Startup backfills recognized
// Nova jobs once, on creating OUT. Manual refresh also covers loose outputs.
func (c *outCollector) scan(root string, automatic bool) {
	if !filepath.IsAbs(root) {
		return
	}
	root = filepath.Clean(root)
	c.mu.Lock()
	s := c.stateLocked(root)
	if s.Scanning {
		c.mu.Unlock()
		return
	}
	s.Scanning = true
	c.mu.Unlock()
	go func() {
		defer func() {
			c.mu.Lock()
			s.Scanning = false
			c.mu.Unlock()
		}()
		if automatic {
			if _, err := os.Stat(root); os.IsNotExist(err) {
				return
			}
			if _, err := os.Lstat(s.Path); err == nil {
				if err := outPlainDir(s.Path); err != nil {
					c.record(root, "", err, true)
				}
				return
			}
		}
		c.mu.Lock()
		s.Copied, s.Unchanged, s.Skipped, s.Failed = 0, 0, 0, 0
		s.LastError = ""
		s.Scanned = true
		c.mu.Unlock()
		if _, err := outDirectory(root); err != nil {
			c.record(root, "", err, true)
			return
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			c.record(root, "", err, true)
			return
		}
		if !automatic {
			c.scanFolder(root, root, false)
		}
		for _, e := range entries {
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.EqualFold(e.Name(), outFolder) {
				continue
			}
			c.scanFolder(root, filepath.Join(root, e.Name()), automatic)
		}
	}()
}

func (a *App) outRoute(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	root := filepath.Clean(a.cfg.WorkRoot)
	a.mu.Unlock()
	if !filepath.IsAbs(root) {
		fail(w, 400, "작업 폴더를 먼저 지정하세요.")
		return
	}
	c := a.outputs()
	switch r.URL.Path {
	case "/api/outputs":
		if r.Method != http.MethodGet {
			fail(w, 405, "Method not allowed")
			return
		}
	case "/api/outputs/open", "/api/outputs/collect":
		if r.Method != http.MethodPost {
			fail(w, 405, "Method not allowed")
			return
		}
		if r.URL.Path == "/api/outputs/collect" {
			c.scan(root, false)
		} else {
			dir, err := outDirectory(root)
			if err == nil {
				err = revealFolder(dir)
			}
			if err != nil {
				fail(w, 400, fmt.Sprintf("OUT 폴더 열기 실패: %v", err))
				return
			}
		}
	default:
		fail(w, 404, "Unknown action")
		return
	}
	respond(w, 200, c.status(root))
}
