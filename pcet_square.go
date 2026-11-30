package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"strings"
)

type pcetSquareRequest struct {
	Protonated, Oxidized, Deprotonated, Radical researchResultRef
	ProtonEh, ElectronEh, HydrogenAtomEh        *float64
	StandardState, ReservoirSource              string
}

type pcetSquareResult struct {
	PT, ETAfterPT, ET, PTAfterET, CPET, Closure float64
	BDFE                                        *float64
	PKa, Temperature                            float64
	States                                      [4]string
	StandardState, ReservoirSource              string
}

// pcetSquare uses the oxidative XH -> X• + H+ + e− convention throughout.
// Energies are stored in Eh and converted only for presentation.
func pcetSquare(req pcetSquareRequest, states [4]researchStateEvidence) (pcetSquareResult, error) {
	var result pcetSquareResult
	if strings.TrimSpace(req.StandardState) == "" || strings.TrimSpace(req.ReservoirSource) == "" || req.ProtonEh == nil || req.ElectronEh == nil ||
		!isFinite(*req.ProtonEh) || !isFinite(*req.ElectronEh) || (req.HydrogenAtomEh != nil && !isFinite(*req.HydrogenAtomEh)) {
		return result, fmt.Errorf("같은 용매·온도·표준상태의 H⁺와 e⁻ 자유에너지 및 출처를 입력하세요")
	}
	a, b, c, d := states[0], states[1], states[2], states[3]
	if a.Composition["H"] < 1 || len(a.Composition) == 0 {
		return result, fmt.Errorf("X–H의 원자 조성을 확인할 수 없습니다")
	}
	lostH := maps.Clone(a.Composition)
	lostH["H"]--
	if lostH["H"] == 0 {
		delete(lostH, "H")
	}
	if !maps.Equal(a.Composition, b.Composition) || !maps.Equal(lostH, c.Composition) || !maps.Equal(lostH, d.Composition) ||
		b.Charge != a.Charge+1 || c.Charge != a.Charge-1 || d.Charge != a.Charge ||
		b.Electrons != a.Electrons-1 || c.Electrons != a.Electrons || d.Electrons != a.Electrons-1 {
		return result, fmt.Errorf("XH, 산화 XH, 탈양성자화 X, 라디칼 X의 조성·전하·전자수가 사각 사이클과 일치하지 않습니다")
	}
	for i, s := range states {
		if s.Settings == "" || s.Settings != a.Settings || s.EngineVersion == "" || s.EngineVersion != a.EngineVersion ||
			!s.Normal || !s.SCFConverged || !s.Optimized || s.ImaginaryCount == nil || *s.ImaginaryCount != 0 ||
			s.Temperature == nil || a.Temperature == nil || !isFinite(*s.Temperature) || *s.Temperature != *a.Temperature || *s.Temperature <= 0 ||
			s.Gibbs == nil || !isFinite(*s.Gibbs) || s.Multiplicity < 1 || s.Electrons < 1 || s.Electrons%2 != (s.Multiplicity-1)%2 {
			return result, fmt.Errorf("상태 %d에서 동일한 계산 수준·온도의 수렴한 최소점 및 전자 상태 증거가 필요합니다", i+1)
		}
		result.States[i] = s.Output
	}
	g0, g1, g2, g3 := *a.Gibbs, *b.Gibbs, *c.Gibbs, *d.Gibbs
	result.PT = g2 - g0 + *req.ProtonEh
	result.ETAfterPT = g3 - g2 + *req.ElectronEh
	result.ET = g1 - g0 + *req.ElectronEh
	result.PTAfterET = g3 - g1 + *req.ProtonEh
	result.CPET = g3 - g0 + *req.ProtonEh + *req.ElectronEh
	result.Closure = (result.PT + result.ETAfterPT) - (result.ET + result.PTAfterET)
	result.Temperature = *a.Temperature
	const gasConstantKcal = 0.00198720425864083
	result.PKa = result.PT * ehToKcal / (gasConstantKcal * result.Temperature * math.Log(10))
	result.StandardState, result.ReservoirSource = req.StandardState, req.ReservoirSource
	if req.HydrogenAtomEh != nil {
		bdfe := g3 - g0 + *req.HydrogenAtomEh
		result.BDFE = &bdfe
	}
	return result, nil
}

func (a *App) pcetSquareRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "Method not allowed")
		return
	}
	var req pcetSquareRequest
	if a.queue == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req) != nil {
		fail(w, 400, "PCET 상태 지정을 읽을 수 없습니다")
		return
	}
	var states [4]researchStateEvidence
	for i, ref := range []researchResultRef{req.Protonated, req.Oxidized, req.Deprotonated, req.Radical} {
		evidence, err := a.queue.researchEvidence(ref)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		states[i] = evidence
	}
	result, err := pcetSquare(req, states)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 200, result)
}
