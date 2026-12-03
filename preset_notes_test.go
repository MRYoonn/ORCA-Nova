package main

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestPresetNotesPersistAcrossVersions(t *testing.T) {
 dir := t.TempDir()
 cfg := filepath.Join(dir, "config.json")
 a := &App{cfgPath:cfg, token:"test"}
 call := func(app *App, method, body string, authorized bool) *httptest.ResponseRecorder {
  req := httptest.NewRequest(method, "/api/preset-notes?session=test", strings.NewReader(body))
  if authorized { req.Header.Set("X-ORCA-Session", "test") }
  w := httptest.NewRecorder()
  app.guard(app.route)(w,req)
  return w
 }
 get := func(app *App) map[string]string {
  w := call(app,http.MethodGet,"",true)
  if w.Code!=200 {t.Fatalf("GET %d: %s",w.Code,w.Body.String())}
  var result struct {Notes map[string]string `json:"notes"`}
  if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
  return result.Notes
 }
 save := func(app *App, key,note string, status int) {
  b,_:=json.Marshal(map[string]string{"key":key,"note":note})
  w:=call(app,http.MethodPost,string(b),true)
  if w.Code!=status{t.Fatalf("POST %d want %d: %s",w.Code,status,w.Body.String())}
 }
 if len(get(a))!=0{t.Fatal("expected empty notes")}
 save(a,"calc:W2","ZnI₂ · T₁\nM06-2X / CPCM",200)
 save(a,"preset:standard","다른 메모",200)
 // Simulate replacement executable and a new webview session.
 b:=&App{cfgPath:cfg,token:"test"}
 if get(b)["calc:W2"]!="ZnI₂ · T₁\nM06-2X / CPCM"{t.Fatal("note lost across app restart")}
 save(b,"calc:W2","수정",200)
 save(b,"calc:W2",strings.Repeat("가",1001),400)
 save(b,"../config","bad",400)
 if call(b,http.MethodPost,`{"key":"calc:W2","note":"unauthorized"}`,false).Code!=403{t.Fatal("unguarded write")}
 if get(b)["calc:W2"]!="수정"{t.Fatal("rejected write modified note")}
 save(b,"calc:W2","",200)
 if n:=get(a);len(n)!=1||n["preset:standard"]!="다른 메모"{t.Fatalf("unexpected notes: %+v",n)}
 if err:=os.WriteFile(a.presetNotesPath(),[]byte("corrupt"),0600);err!=nil{t.Fatal(err)}
 save(a,"calc:W2","overwrite",500)
 raw,_:=os.ReadFile(a.presetNotesPath())
 if string(raw)!="corrupt"{t.Fatal("corrupt data overwritten")}
}
