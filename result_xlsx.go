package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
)

const xlsxMIMEBase = "application/vnd.openxmlformats-officedocument.spreadsheetml"
const xlsxMIME = xlsxMIMEBase + ".sheet"

func resultXLSXRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var rows [][]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.UseNumber()
	if err := decoder.Decode(&rows); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, http.StatusBadRequest, "선택한 결과 표를 읽을 수 없습니다")
		return
	}
	data, err := resultXLSX(rows)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", xlsxMIME)
	w.Header().Set("Content-Disposition", `attachment; filename="orca_selected_results.xlsx"`)
	_, _ = w.Write(data)
}

func resultXLSX(rows [][]any) ([]byte, error) {
	if len(rows) < 2 || len(rows) > 10001 || len(rows[0]) == 0 || len(rows[0]) > 32 {
		return nil, fmt.Errorf("결과 표에는 최대 10,000행과 32열을 포함할 수 있습니다")
	}
	const spreadsheet = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	const documentRels = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const packageRels = "http://schemas.openxmlformats.org/package/2006/relationships"
	var sheet bytes.Buffer
	fmt.Fprintf(&sheet, `<worksheet xmlns="%s"><sheetData>`, spreadsheet)
	for i, row := range rows {
		if len(row) != len(rows[0]) {
			return nil, fmt.Errorf("결과 표의 열 수가 일치하지 않습니다")
		}
		fmt.Fprintf(&sheet, `<row r="%d">`, i+1)
		for j, cell := range row {
			// Excel columns A through AF cover the comparison table.
			column := string(rune('A' + j%26))
			if j >= 26 {
				column = "A" + column
			}
			address := fmt.Sprintf("%s%d", column, i+1)
			switch value := cell.(type) {
			case nil:
			case string:
				if len([]rune(value)) > 16000 {
					return nil, fmt.Errorf("결과 표의 셀 텍스트가 너무 깁니다")
				}
				fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">`, address)
				_ = xml.EscapeText(&sheet, []byte(value))
				sheet.WriteString(`</t></is></c>`)
			case json.Number:
				if _, err := value.Float64(); err != nil {
					return nil, fmt.Errorf("결과 표에 Excel에서 읽을 수 없는 숫자가 있습니다")
				}
				fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, address, value)
			default:
				return nil, fmt.Errorf("결과 표에는 숫자와 텍스트를 사용할 수 있습니다")
			}
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	parts := []struct{ path, xml string }{
		{"[Content_Types].xml", fmt.Sprintf(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="%s.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="%s.worksheet+xml"/></Types>`, xlsxMIMEBase, xlsxMIMEBase)},
		{"_rels/.rels", fmt.Sprintf(`<Relationships xmlns="%s"><Relationship Id="rId1" Type="%s/officeDocument" Target="xl/workbook.xml"/></Relationships>`, packageRels, documentRels)},
		{"xl/workbook.xml", fmt.Sprintf(`<workbook xmlns="%s" xmlns:r="%s"><sheets><sheet name="ORCA Nova Results" sheetId="1" r:id="rId1"/></sheets></workbook>`, spreadsheet, documentRels)},
		{"xl/_rels/workbook.xml.rels", fmt.Sprintf(`<Relationships xmlns="%s"><Relationship Id="rId1" Type="%s/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`, packageRels, documentRels)},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for _, part := range parts {
		file, err := archive.Create(part.path)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(file, xml.Header+part.xml); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
