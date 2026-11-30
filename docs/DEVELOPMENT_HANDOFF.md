# ORCA Nova 개발 인수인계

## 2026-11-22

- 브랜치 `feat/glorius-si-workflow`, [병합된 PR #56](https://github.com/MRYoonn/ORCA-Nova/pull/56).
- 최신 제품 코드 커밋 [a1e773895c0b1dc859dd19134d3da907ca40d782](https://github.com/MRYoonn/ORCA-Nova/commit/a1e773895c0b1dc859dd19134d3da907ca40d782). 이 문서의 커밋은 `git rev-parse HEAD`로 확인한다.
- 공개 버전 [Stable v1.7.0](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.7.0), [Beta v1.8.0-rc.2](https://github.com/MRYoonn/ORCA-Nova/releases/tag/v1.8.0-rc.2). 사용자 승인 후 배포했으며, 태그는 `966159f9719e0a9f104db5bdc509335f51d00cbd`를 가리킨다.

### 변경

- `glorius_workflow.go`, `preflight.go`, `main.go`, `report.go`에서 Glorius 검증 강화. GOAT/Opt/Freq/SP는 실제 `* xyzfile`과 실행 계획이 일치해야 한다. Opt/Freq로 선언된 단계에서 IRC와 상충하는 Opt/OptTS 조합을 차단한다. Composite Gibbs는 저수준과 고수준 단계가 이번 실행 또는 재시작 검증을 모두 통과한 경우 계산하며, 디스크 INP의 XYZ 참조를 보고서 생성 시 다시 확인한다.
- `eta.go`, `batch_summary.go`에서 단계 ETA와 Batch ETA가 동일한 기록 기반 시간 범위를 사용한다. 현재 단계에서 이미 경과한 시간을 범위 양 끝에서 뺀다. Batch 하한은 동시 실행 수, CPU, RAM 예약 한도에 근거하며, 상한은 직렬 실행을 가정한다. 자원 대기 및 재시도 시간은 별도로 변동한다.
- `assets/desktop.html`의 Batch와 Results에서 작업별 결과 폴더 경로를 복사할 수 있다. `tests/batch-ui.cjs`에서 클릭한 작업과 복사된 경로가 일치하는지 검증한다.
- `tests/batch-http.cjs`는 Batch Workspace로 이동하고 수동 자원 설정을 열도록 수정했다. 이전 테스트는 숨겨진 동시 실행 입력에서 대기하다 실패했다.

### 검증

- 로컬 Go 전체 회귀와 `go vet ./...` 통과. 공개 ORCA 6.1.1의 원본 blob을 확인한 뒤 SP, Opt/Freq, PES Scan, TDDFT, triplet 출력 5개 파서 검증 통과. Glorius의 GOAT→Opt/Freq→SP 실행 분기는 Mock ORCA로 검증했다.
- Chromium의 워크플로 지정 회귀 7개 및 JavaScript 구문 검사 통과. Chromium과 로컬 Go 서버를 연결한 4개 XYZ, 2개 병렬, 실패 후 재시작, 결과 TXT/JSON/CSV 내보내기 통과. 업데이트 UI는 로컬 Playwright 기본 브라우저 경로가 비어 있어 설치된 시스템 Chromium을 연결해 재검증했다.
- 로컬 Windows amd64 Go EXE와 테스트 바이너리 교차 빌드 통과. Windows WebView2와 Portable ZIP/EXE 실행 검증은 GitHub의 Windows CI에서 수행한다.
- 최종 PR HEAD `745d195cf4c3a1f178afbcd8476ac3f1c5544d42`의 [Windows Portable](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44996147146), [Chromium](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44996147224), [Golden/Go](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44996147182) 통과. [Beta Release Windows Portable](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44996292281)에서 Windows WebView2 빌드, ZIP 패키징, 실제 EXE 버전·로컬 API 스모크 검증과 공개가 모두 성공했다.
- 익명으로 내려받은 공개 ZIP의 SHA-256은 `dbe0aa3bf47fbdeeba86ee82176be28e4bf33e1657f468fb765501c6f97a6735`로 공개 체크섬과 일치한다. ZIP 무결성 및 두 EXE와 WebView2 DLL 포함을 확인했다. GitHub Release는 Pre-release로 표시되고 최신 Stable 링크는 `v1.7.0`을 가리킨다. 업데이트 채널 필터링과 저장은 Go 및 Chromium 회귀에서 확인했다.
- 인수인계 당시 `8238886`의 [Windows](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44947636166), [Chromium](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44947636098), [Golden/Go](https://github.com/MRYoonn/ORCA-Nova/actions/runs/44947636093) 성공 기록을 공개 페이지에서 확인했다. [변경 커밋의 CI](https://github.com/MRYoonn/ORCA-Nova/commit/a1e773895c0b1dc859dd19134d3da907ca40d782/checks)는 여기서 확인한다.

### 재개 지점

1. 실제 Windows ORCA 6.x/xTB 환경에서 Glorius Workflow를 실행한다. GOAT 산출 XYZ, DFT 단계 검증, Composite Gibbs와 재시작을 확인하고 결과를 `docs/GLORIUS_2026_SI_WORKFLOW.md`에 기록한다.
2. P1은 `queue.go`의 자동 자원 할당 및 Batch 재개 흐름에서 이어간다. 사용자 지정 자동 동시 실행 수의 효과와 ORCA/MPI 프로세스의 실제 CPU/RAM을 Windows에서 확인한다.
3. P2는 `docs/GLORIUS_2026_SI_WORKFLOW.md`에서 이어간다. 원본 INP, 실제 ORCA 6.x/xTB 실행, 독립 conformer 재순위화와 결과 분석이 남았다. Golden은 OUT 파서의 검증 범위다.

## D9 HAT and ORCA keyword compatibility

- Based on Stable v1.9.1 at `56ec867`. Development branch `feat/hat-workflow-compat`. Beta candidate `v1.10.0-rc.1`.
- `orca_keywords.go` and `assets/desktop.html` own the ORCA 6 Functional labels and execution spellings. Checks cover 45 calculations, 29 presets and 123 generated INPs, plus the existing Batch, Glorius, SI and Triplet suites.
- `hat_mapping.go` and `hat_workflow.go` check the declared H transfer, optimized endpoint graphs, common model and final NEB-TS artifact. `hat_restart.go` resumes from checked outputs. `hat_export.go` uses the desktop execution and validation pipeline in the Windows ZIP.
- Resume validation on a licensed Windows ORCA 6.0.1/6.1.x workstation with the reported H14/H17 XYZ pair. Record the final NEB-TS artifact and IRC endpoint names, then qualify Hessian handoff with the applicable ORCA manual and execution results. ORCA 7 is unqualified.

## Batch final INP editor

- Development branch `feat/batch-final-inp-editor` starts from Stable `v1.10.0` at `d933245`.
- Batch shows a compact molecule list and a per-stage editor. Edits update the draft immediately, and the app saves it locally in `batch-draft.json` for the next session. Per-molecule preset replacement requires confirmation for Modified input, and bulk preset application leaves those drafts alone.
- Select molecules, open the common settings, and review the before/after INPs before applying. The edits preserve each stage's Charge / Multiplicity. Optimization thresholds affect optimization stages. Literature-level workflows and custom override blocks are guarded against incompatible bulk changes.
- The final preview uses the server's normalized, resource-planned INP files. Submission consumes the approval for that exact request. The scheduler waits if memory falls and verifies each saved INP before starting the process.
- Edited inputs remain fixed unless the molecule enables Auto PAL/MaxCore. Auto rewrites the two numeric settings and preserves the rest of the file. Dynamic dispatch allocation remains available to existing callers that use the earlier submission API.
- Local Go Test/Vet, Chromium, browser + authenticated backend and Windows amd64 cross-build passed. Queue regression checks the exact bytes read by a mock ORCA child. Real licensed ORCA was unavailable in the cloud test environment.

## v1.11.1 candidate work

- Based on v1.11.0 Stable, which contains `e64328d`.
- Phase 1 increment adds Batch editor tools, staged input and producer-output integrity, and draft flush on normal close. Phase 2 increment adds source-line OUT diagnostics to the parser and failure reports.
- Licensed workstation minimum acceptance uses W2 with an installed ORCA 6.0.1 or 6.1.x. After running both stages, use `tests/windows-orca6-smoke-check.ps1 -OrcaExe <absolute-exe> -JobFolder <result-folder> -RequireBothStates -RequireFrequency`. Then compare an approved Batch INP to the saved execution INP and check the real OUT. For Triplet GBW/CUBE acceptance, use `tests/Windows-Triplet-RealORCA-Acceptance.ps1`. Repeat separately per engine version.
- Pending work includes Queue mass actions, generated Hessian and arbitrary external input provenance, scientifically guided recovery workflows, and Phases 3–8.

## v1.12.0-rc.1 candidate work

- Branch `feat/batch-stability-recovery` continues the reviewed `v1.11.0` baseline through the preceding diagnostics and research-comparison branches.
- Queue supports selected hold release/cancel/history removal, failed-only retry, and explicit restart from a verified prefix. The failed run's original folder remains available. Recovery drafts show original and final INP during their next approval.
- Added configurable result evidence columns and selected CSV/TXT/Markdown export, an evidence-labelled D9 Gibbs SVG, and single-electron excited-state redox estimates recording E00 source, solvent and electrode.
- Remaining work includes Windows crash/orphan recovery, arbitrary external-reference and Hessian provenance, general multi-path TS/IRC confirmation and energy corrections, advanced spectroscopy and orbital/trajectory visualization, and full project archive/migration. See the licensed-workstation checks in the preceding section.

## v1.12.0-rc.2 candidate work

- Adds native Excel export for selected comparison rows, including numeric energy cells, literal OUT paths and blank cells for missing energy. Verified authenticated download in Chromium and read the resulting workbook with `openpyxl`.
- Adds duplication of selected Queue jobs into independent excluded Batch drafts. Chromium verifies two selected requests retain both workflow stages and require a separate execution review.

## v1.12.0-rc.3

- The source includes the follow-up Windows smoke changes from `1bf7c52`. Private Windows Job Objects and a per-profile Queue lock cover normal dispatch, explicit cancellation and backend death. Windows CI exercises an owned Mock descendant and an unrelated process. Actual Windows reboot and installed ORCA/MPI remain separate acceptance tasks.
- Batch review binds the executable and attached files to the approved payload. Verified stage receipts retain producing INP, input/output digests, and timestamp. Existing retry results remain available in per-Queue attempt history.
- Batch / Queue exposes public Windows installation-test drafts and per-attempt evidence reports. The installed engine path and digest precede execution, and the observed version comes from the OUT banner. Licensed NEB-TS/IRC and GBW/Hessian acceptance remain pending.

## v1.13.0 candidates

- RC.1 adds one-electron research drafts and completed-OUT vertical/adiabatic redox analysis. RC.2 adds the oxidative PCET square and user-confirmed, evidence-bound atom labels with signed population comparisons and exports.
- Next work includes internal redox standards, PCET combination screening, chemical mapping acceptance for the uracil family, excited-state analysis, general reaction mechanisms and project archive/restore. The Windows acceptance drafts remain available for locally installed ORCA engines.

## Photochemistry development

- The `feat/research-uvvis` branch adds Gaussian UV–Vis simulation from completed TD-DFT Singlet roots and electric-dipole oscillator strengths. The plot reports oscillator strength per eV and exports CSV and SVG. The input and output paths and observed engine version remain visible.
- The synthetic integration check preserves the supplied oscillator-strength area. A separate benzene fixture reads actual ORCA 6.1.1 transition data. SOC, NTO, root tracking, linewidth prediction and experimental spectral validation are pending.
