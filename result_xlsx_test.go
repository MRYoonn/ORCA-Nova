package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResultXLSXRoute(t *testing.T) {
	app := &App{token: "test"}
	request := func(token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/results/xlsx?session=test", strings.NewReader(body))
		req.Header.Set("X-ORCA-Session", token)
		res := httptest.NewRecorder()
		app.guard(app.route)(res, req)
		return res
	}
	if res := request("missing", `[]`); res.Code != http.StatusForbidden {
		t.Fatalf("unguarded route returned %d", res.Code)
	}
	res := request("test", `[["원본 OUT","Gibbs (Eh)","기준 대비"],["=HYPERLINK(\"file\") & 결과",-75.125,null]]`)
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != xlsxMIME {
		t.Fatalf("response %d: %s", res.Code, res.Body.String())
	}
	book, err := zip.NewReader(bytes.NewReader(res.Body.Bytes()), int64(res.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	file, err := book.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	sheet, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(sheet, []byte(`r="A2" t="inlineStr"`)) || !bytes.Contains(sheet, []byte(` &amp; 결과`)) ||
		!bytes.Contains(sheet, []byte(`<c r="B2"><v>-75.125</v></c>`)) || bytes.Contains(sheet, []byte(`r="C2"`)) {
		t.Fatalf("lost text, numeric or blank cell semantics: %s", sheet)
	}
	for _, body := range []string{`[]`, `[["A","B"],[1]]`, `[["A"],[1e999]]`, `[["A"],[{}]]`, `[["A"],[1]] []`} {
		if res := request("test", body); res.Code != http.StatusBadRequest {
			t.Fatalf("invalid input %s returned %d", body, res.Code)
		}
	}
}
