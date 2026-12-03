package main

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "unicode/utf8"
)

var presetNoteKey = regexp.MustCompile(`^(preset|calc):[A-Za-z0-9_-]{1,80}$`)

const maxPresetNotes = 512
const maxPresetNoteRunes = 1000

// Separate from application binaries, WebView origin, job data, and config schema.
// The update installer may replace executables but must not replace user notes.
func (a *App) presetNotesPath() string {
 return filepath.Join(filepath.Dir(a.cfgPath), "preset_notes.json")
}

func readPresetNotes(path string) (map[string]string, error) {
 b, err := os.ReadFile(path)
 if errors.Is(err, os.ErrNotExist) { return map[string]string{}, nil }
 if err != nil { return nil, err }
 if len(b) > 4<<20 { return nil, errors.New("preset notes file is too large") }
 var notes map[string]string
 if err := json.Unmarshal(b, &notes); err != nil { return nil, err }
 if notes == nil { return nil, errors.New("invalid preset notes format") }
 return notes, nil
}

func writePresetNotes(path string, notes map[string]string) error {
 dir := filepath.Dir(path)
 if err := os.MkdirAll(dir, 0700); err != nil { return err }
 b, err := json.MarshalIndent(notes, "", "  ")
 if err != nil { return err }
 f, err := os.CreateTemp(dir, ".preset-notes-*")
 if err != nil { return err }
 name := f.Name()
 defer os.Remove(name)
 if _, err = f.Write(b); err != nil { _ = f.Close(); return err }
 if err = f.Sync(); err != nil { _ = f.Close(); return err }
 if err = f.Close(); err != nil { return err }
 return os.Rename(name, path)
}

func (a *App) presetNotesRoute(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodGet && r.Method != http.MethodPost {
  fail(w, 405, "Method not allowed"); return
 }
 a.cfgWriteMu.Lock()
 defer a.cfgWriteMu.Unlock()
 path := a.presetNotesPath()
 notes, err := readPresetNotes(path)
 if err != nil { fail(w, 500, "개인 메모 파일을 읽지 못했습니다. 원본 파일은 변경하지 않았습니다."); return }
 if r.Method == http.MethodGet { respond(w, 200, map[string]interface{}{"notes":notes}); return }
 var req struct { Key string `json:"key"`; Note string `json:"note"` }
 d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
 d.DisallowUnknownFields()
 if err := d.Decode(&req); err != nil { fail(w, 400, "잘못된 메모 요청입니다."); return }
 if err := d.Decode(new(interface{})); err != io.EOF { fail(w, 400, "잘못된 메모 요청입니다."); return }
 if !presetNoteKey.MatchString(req.Key) || !utf8.ValidString(req.Note) || utf8.RuneCountInString(req.Note) > maxPresetNoteRunes {
  fail(w, 400, "메모 ID 또는 길이를 확인하세요 (최대 1000자)."); return
 }
 if strings.TrimSpace(req.Note) == "" { delete(notes, req.Key) } else {
  if _, exists := notes[req.Key]; !exists && len(notes) >= maxPresetNotes { fail(w, 400, "개인 메모 저장 한도에 도달했습니다."); return }
  notes[req.Key] = req.Note
 }
 if err := writePresetNotes(path, notes); err != nil { fail(w, 500, "개인 메모를 저장하지 못했습니다."); return }
 respond(w, 200, map[string]interface{}{"notes":notes})
}
