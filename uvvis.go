package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
)

const evNanometer = 1239.841984332

type uvvisRequest struct {
	Result researchResultRef
	FWHMEV float64
}
type uvvisLine struct {
	Root                                       int
	EnergyEV, WavelengthNM, OscillatorStrength float64
}
type uvvisPoint struct{ EnergyEV, IntensityPerEV float64 }
type uvvisResult struct {
	Lines                        []uvvisLine
	Points                       []uvvisPoint
	Missing                      int
	FWHMEV                       float64
	Output, Input, EngineVersion string
}

func simulateUVVis(roots []ExcitedRoot, width float64) (uvvisResult, error) {
	result := uvvisResult{FWHMEV: width}
	if !isFinite(width) || width < .01 || width > 3 {
		return result, fmt.Errorf("Gaussian FWHM은 0.01–3 eV 범위여야 합니다")
	}
	for _, r := range roots {
		if r.Kind != "S" {
			continue
		}
		if r.OscillatorStrength == nil || !isFinite(r.EV) || r.EV <= 0 || !isFinite(*r.OscillatorStrength) || *r.OscillatorStrength < 0 {
			result.Missing++
			continue
		}
		wave := evNanometer / r.EV
		// The parser supplies the transition-table wavelength when available.
		// Check it against the root energy before using the corresponding fosc.
		if r.WavelengthNM == nil || !isFinite(*r.WavelengthNM) || math.Abs(*r.WavelengthNM-wave) > math.Max(.5, .015*wave) {
			result.Missing++
			continue
		}
		result.Lines = append(result.Lines, uvvisLine{r.Root, r.EV, wave, *r.OscillatorStrength})
	}
	if len(result.Lines) == 0 {
		return result, fmt.Errorf("에너지와 oscillator strength가 일치하는 Singlet 흡수 근거가 없습니다")
	}
	sort.SliceStable(result.Lines, func(i, j int) bool { return result.Lines[i].EnergyEV < result.Lines[j].EnergyEV })
	sigma := width / (2 * math.Sqrt(2*math.Log(2)))
	lo := math.Max(0, result.Lines[0].EnergyEV-5*sigma)
	hi := result.Lines[len(result.Lines)-1].EnergyEV + 5*sigma
	grid := max(801, int(math.Ceil((hi-lo)*8/width))+1)
	if grid > 16001 {
		return result, fmt.Errorf("에너지 범위에 비해 선폭이 너무 작습니다. FWHM을 높이세요")
	}
	result.Points = make([]uvvisPoint, grid)
	for i := range result.Points {
		e := lo + (hi-lo)*float64(i)/float64(grid-1)
		value := 0.0
		start := sort.Search(len(result.Lines), func(i int) bool { return result.Lines[i].EnergyEV >= e-8*sigma })
		for _, line := range result.Lines[start:] {
			if line.EnergyEV > e+8*sigma {
				break
			}
			z := (e - line.EnergyEV) / sigma
			value += line.OscillatorStrength * math.Exp(-.5*z*z)
		}
		result.Points[i] = uvvisPoint{e, value / (sigma * math.Sqrt(2*math.Pi))}
	}
	return result, nil
}

func (a *App) uvvisRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "Method not allowed")
		return
	}
	var req uvvisRequest
	if a.queue == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req) != nil {
		fail(w, 400, "스펙트럼 입력을 읽을 수 없습니다")
		return
	}
	entry, stage, err := a.queue.researchStage(req.Result)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	inputPath := filepath.Join(entry.Job.Folder, stage.Input)
	input, err := os.ReadFile(inputPath)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	var approved []byte
	for _, file := range entry.Request.Files {
		if file.Name == stage.Input {
			approved = file.bytes()
			break
		}
	}
	if len(approved) == 0 || !bytes.Equal(input, approved) {
		fail(w, 400, "승인 INP와 저장된 INP가 다릅니다")
		return
	}
	evidence, output, err := readResearchOUT(entry, stage, string(input))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if !evidence.Normal || !evidence.SCFConverged || evidence.EngineVersion == "" {
		fail(w, 400, "정상 종료 및 SCF 수렴을 확인한 OUT이 필요합니다")
		return
	}
	result, err := simulateUVVis(evidence.Roots, req.FWHMEV)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	result.Output, result.Input, result.EngineVersion = output, inputPath, evidence.EngineVersion
	respond(w, 200, result)
}
