package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type outputDiagnosis struct {
	Code     string
	Line     int
	Evidence string
	Review   string
}

var orcaProgramVersion = regexp.MustCompile(`(?i)^\s*Program Version\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)\b`)

var diagnosisRules = []struct {
	code   string
	match  *regexp.Regexp
	review string
}{
	{"charge-multiplicity", regexp.MustCompile(`(?i)(odd number of electrons|even number of electrons|multiplicity.*(impossible|inconsistent)|charge.*multiplicity.*(incompatible|inconsistent))`), "XYZ 전자 수, Charge 및 Multiplicity의 홀짝을 확인하세요."},
	{"input-keyword", regexp.MustCompile(`(?i)(UNRECOGNIZED OR DUPLICATED KEYWORD|UNKNOWN KEYWORD|UNRECOGNIZED FUNCTIONAL|UNKNOWN FUNCTIONAL|BASIS SET.*(NOT FOUND|NOT AVAILABLE))`), "OUT의 ORCA 버전과 Functional·Basis Set·키워드를 대조하세요. M06-2X의 실행 표기는 M062X입니다."},
	{"scf", failedSCF, "OUT의 마지막 SCF cycle, 전자 상태와 초기 guess를 확인하세요."},
	{"optimization", regexp.MustCompile(`(?i)(OPTIMIZATION (?:HAS )?(?:NOT CONVERGED|DID NOT CONVERGE)|MAXIMUM NUMBER OF OPTIMIZATION CYCLES)`), "마지막 구조, 제약 조건, 최적화 cycle 기록을 확인하세요."},
	{"td-meta-gradient", regexp.MustCompile(`(?i)(meta-GGA functionals can only be used|choose the libXC functional|meta-GGA.*excited.state gradient)`), "TD-DFT Root Opt에 native meta-GGA를 사용할 수 없습니다. 새 LibXC %method INP를 검토하고 완료된 S0 XYZ를 보존하세요. T1 UKS만 필요하면 B3 / Multiplicity 3 + Spin Density를 사용하세요."},
	{"td-dft", regexp.MustCompile(`(?i)((TD-DFT|TDDFT|CIS|ROOT).{0,60}(failed|not converged|out of range|does not exist))`), "NRoots, IRoot, spin 상태 및 root 추적 기록을 확인하세요."},
	{"memory", regexp.MustCompile(`(?i)(OUT OF MEMORY|INSUFFICIENT MEMORY|FAILED TO ALLOCATE|CANNOT ALLOCATE MEMORY)`), "가용 RAM과 동시 실행 수, PAL 및 MaxCore를 검토하세요."},
	{"mpi", regexp.MustCompile(`(?i)(MPI_ABORT|MPI_INIT.*(FAIL|ERROR)|mpiexec.*(not found|failed|unable)|not enough slots)`), "ORCA 버전에 맞는 MPI 설치와 실행 경로, 슬롯 수를 확인하세요."},
	{"reference", regexp.MustCompile(`(?i)((cannot|could not|failed to) open.*\.xyz|\.xyz.*not found)`), "참조 파일의 이름과 검증된 선행 단계 산출물을 확인하세요."},
	{"hessian-gbw", regexp.MustCompile(`(?i)((cannot|could not|failed to) (open|read).*\.(gbw|hess)|\.(gbw|hess).*(not found|incompatible)|invalid (gbw|hessian))`), "같은 계산에서 검증된 Hessian/GBW와 ORCA 버전을 확인하세요."},
	{"neb-irc", regexp.MustCompile(`(?i)((NEB-TS|IRC).{0,80}(failed|not converged|did not converge))`), "수렴한 TS 구조와 목표 imaginary mode, 양방향 IRC 연결을 확인하세요."},
}

func addOutputDiagnoses(out []outputDiagnosis, line string, number int) []outputDiagnosis {
	for _, rule := range diagnosisRules {
		if !rule.match.MatchString(line) {
			continue
		}
		seen := false
		for _, d := range out {
			if d.Code == rule.code {
				seen = true
				break
			}
		}
		if seen {
			continue
		}
		evidence := strings.TrimSpace(line)
		runes := []rune(evidence)
		if len(runes) > 360 {
			evidence = string(runes[:360]) + "…"
		}
		out = append(out, outputDiagnosis{rule.code, number, evidence, rule.review})
	}
	return out
}

func diagnosesFromFile(path string) []outputDiagnosis {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	var out []outputDiagnosis
	for line := 1; scanner.Scan(); line++ {
		out = addOutputDiagnoses(out, scanner.Text(), line)
	}
	return out
}

func formatDiagnoses(diagnostics []outputDiagnosis) string {
	if len(diagnostics) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n[OUT 진단]\n")
	for _, d := range diagnostics {
		fmt.Fprintf(&b, "- %s · OUT %d행\n  %s\n  %s\n", d.Code, d.Line, d.Evidence, d.Review)
	}
	b.WriteString("재실행 전에 원본 파일을 보존하고, Batch에서 수정 전후 INP를 비교한 뒤 최종 INP를 승인하세요.\n")
	return b.String()
}
