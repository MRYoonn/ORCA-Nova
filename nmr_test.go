package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNMRDesktopIntegration(t *testing.T) {
	app := &App{token: "test", cfgPath: filepath.Join(t.TempDir(), "config.json")}
	call := func(method, url, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		if body != "" {
			r.Header.Set("X-ORCA-Session", "test")
		}
		w := httptest.NewRecorder()
		app.guard(app.route)(w, r)
		if w.Code != want {
			t.Fatalf("want %d got %d: %.200s", want, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	html := call("GET", "/?session=test", "", 200)
	for _, marker := range []string{"nav-nmr", "workspacePage(", "novaNMRFiles", "nav-calculation", "nav-batch"} {
		if !bytes.Contains(html, []byte(marker)) {
			t.Fatal(marker)
		}
	}
	const url = "/api/nmr?session=test"
	call("GET", "/api/nmr", "", 403)
	call("POST", url, "", 403)
	call("DELETE", url, "", 405)
	call("POST", url, "{}", 400)
	call("GET", url, "", 200)
	const initial = `{"version":1,"records":[],"compounds":[]}`
	save := `{"revision":"","data":` + initial + `}`
	call("POST", url, save, 200)
	call("POST", url, save, 409)
	var loaded nmrEnvelope
	if err := json.Unmarshal(call("GET", url, "", 200), &loaded); err != nil || loaded.Revision != nmrHash([]byte(initial)) {
		t.Fatal("bad revision", err)
	}
	call("POST", url, `{"revision":"`+loaded.Revision+`","data":{"version":1,"records":[],"compounds":[],"serial":true}}`, 200)
	path := filepath.Join(filepath.Dir(app.cfgPath), "nmr-v1.json")
	if b, err := os.ReadFile(path + ".bak"); err != nil || string(b) != initial {
		t.Fatal("backup", err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	call("POST", url, save, 500)
	if b, _ := os.ReadFile(path); string(b) != "broken" {
		t.Fatal("corrupt data overwritten")
	}
	if _, err := os.Stat(app.cfgPath); !os.IsNotExist(err) {
		t.Fatal("settings file touched")
	}
}
