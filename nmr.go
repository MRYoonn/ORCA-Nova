package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// The calculator is part of the authenticated desktop document, with no new
// listener, CDN, browser storage or dependencies on the ORCA calculation queue.
//
//go:embed assets/nmr.css
var nmrStyles []byte

//go:embed assets/nmr-model.js
var nmrModel []byte

//go:embed assets/nmr-files.js
var nmrFiles []byte

//go:embed assets/nmr-ui.js
var nmrUI []byte

func desktopDocument(html []byte) []byte {
	start, end, ok := bytes.Cut(html, []byte("</body>"))
	if !ok {
		return html
	}
	return bytes.Join([][]byte{start, []byte("<style>"), nmrStyles, []byte("</style><script>"),
		nmrModel, nmrFiles, nmrUI, []byte("</script><script>"), outArchiveUI, []byte("</script></body>"), end}, []byte("\n"))
}

const nmrMaxBytes = 24 << 20

type nmrEnvelope struct {
	Revision string          `json:"revision"`
	Data     json.RawMessage `json:"data"`
}

func nmrValid(b []byte) bool {
	var data struct {
		Version   int               `json:"version"`
		Records   []json.RawMessage `json:"records"`
		Compounds []json.RawMessage `json:"compounds"`
	}
	return len(b) <= nmrMaxBytes && json.Unmarshal(b, &data) == nil && data.Version == 1 &&
		data.Records != nil && len(data.Records) <= 2500 && data.Compounds != nil && len(data.Compounds) <= 800
}

func nmrHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func nmrWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".nmr-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// One file next to config.json. A stale view must reload before saving again.
func (a *App) nmrRoute(w http.ResponseWriter, r *http.Request) {
	var in nmrEnvelope
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, nmrMaxBytes+1024))
		if err != nil || json.Unmarshal(body, &in) != nil || !nmrValid(in.Data) {
			fail(w, 400, "NMR 데이터 형식 또는 크기를 확인하세요 (최대 24 MiB).")
			return
		}
	default:
		fail(w, 405, "Method not allowed")
		return
	}
	a.nmrMu.Lock()
	defer a.nmrMu.Unlock()
	path := filepath.Join(filepath.Dir(a.cfgPath), "nmr-v1.json")
	current, err := os.ReadFile(path)
	var out nmrEnvelope
	if err == nil && nmrValid(current) {
		out = nmrEnvelope{Revision: nmrHash(current), Data: current}
	} else if !errors.Is(err, os.ErrNotExist) {
		fail(w, 500, "기존 NMR 기록을 읽을 수 없습니다. 원본을 유지했습니다. nmr-v1.json.bak 파일을 확인하세요.")
		return
	}
	if r.Method == http.MethodGet {
		respond(w, 200, out)
		return
	}
	if in.Revision != out.Revision {
		fail(w, 409, "다른 창에서 기록이 변경되었습니다. 현재 표를 CSV로 내보낸 뒤 다시 불러오세요.")
		return
	}
	if current != nil && nmrWrite(path+".bak", current) != nil {
		fail(w, 500, "백업을 만들 수 없어 원본을 유지했습니다.")
		return
	}
	if nmrWrite(path, in.Data) != nil {
		fail(w, 500, "NMR 기록 저장에 실패했습니다. CSV로 내보내세요.")
		return
	}
	respond(w, 200, map[string]string{"revision": nmrHash(in.Data)})
}
