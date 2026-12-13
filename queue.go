package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type QueueLimits struct {
	Concurrency int `json:"concurrency"`
	CPU         int `json:"cpu"`
	RAMMB       int `json:"ramMB"`
}
type QueueEntry struct {
	Project *queueProject `json:"project,omitempty"`
	ID      string     `json:"id"`
	Label   string     `json:"label"`
	State   string     `json:"state"`
	Held    bool       `json:"held"`
	Request RunRequest `json:"request"`
	CPU     int        `json:"cpu"`
	RAMMB   int        `json:"ramMB"`
	AutoResources bool `json:"autoResources,omitempty"`
	AutoEligible bool `json:"autoEligible,omitempty"`
	ReviewedInput bool `json:"reviewedInput,omitempty"`
	Engine reviewedEngine `json:"engine,omitzero"`
	WaitReason string `json:"waitReason,omitempty"`
	Job     *Job       `json:"job"`
	PreviousAttempts []Job `json:"previousAttempts,omitempty"`
	AtomLabels map[string]map[string]atomLabel `json:"atomLabels,omitempty"`
	ETA     etaView    `json:"eta"`
	worker  *App
	cancel  context.CancelFunc
}
type JobQueue struct {
	BatchETA    string `json:"batchEta"`
	ExportError string `json:"exportError,omitempty"`
	mu          sync.Mutex
	Jobs        []*QueueEntry `json:"jobs"`
	Limits      QueueLimits   `json:"limits"`
	Paused      bool          `json:"paused"`
	Error       string        `json:"error,omitempty"`
	path        string
	app         *App
	autoRetry bool
	review *queueReview
	draft batchDraftStore
	resourceProbe func() resourceSystem
}

func (q *JobQueue) probeResources() resourceSystem {
	if q.resourceProbe!=nil {return q.resourceProbe()}
	return systemResources()
}

var orcaLineComments = regexp.MustCompile(`#[^\r\n]*`)
var palKeyword = regexp.MustCompile(`(?i)\bPAL(\d+)\b`)

func resources(req RunRequest) (cpu, ram int, err error) {
	seenStages := map[string]bool{}
	files := map[string]string{}
	for _, f := range req.Files {
		files[f.Name] = f.Content
	}
	for _, s := range req.Stages {
		key := strings.ToLower(s.Input)
		if seenStages[key] {
			return 0, 0, fmt.Errorf("중복 단계 INP: %s", s.Input)
		}
		seenStages[key] = true
		if name:=stageGeometry(s);name!="" {
			for _, f := range req.Files {
				if strings.EqualFold(f.Name, name) {
					return 0, 0, fmt.Errorf("최적화 산출물 이름이 등록 XYZ와 충돌합니다: %s", name)
				}
			}
		}
		inp := files[s.Input]
		refs, err := stageReferences(inp)
		if err != nil { return 0, 0, fmt.Errorf("%s: %w", s.Input, err) }
		for _, name := range refs {
			if !strings.EqualFold(filepath.Ext(name), ".gbw") { continue }
			if req.Triplet!=nil {
				if !tripAllowInternalMORead(req,s,inp) { return 0, 0, fmt.Errorf("%s: Triplet 내부 GBW 참조가 다릅니다", s.Input) }
				continue
			}
			approved := false
			for _, file := range req.Files { if strings.EqualFold(file.Name,name)&&len(file.Data)>0 { approved = true; break } }
			if !approved { return 0,0,fmt.Errorf("%s: GBW를 참조 파일로 등록하세요: %s",s.Input,name) }
		}
		if len(xyzHeader.FindAllStringSubmatch(inp, -1)) != 1 {
			return 0, 0, fmt.Errorf("%s: Queue는 * xyzfile 입력 한 개가 필요합니다", s.Input)
		}
		p := 1
		resourceInput:=orcaLineComments.ReplaceAllString(inp,"")
		procs := nprocsRx.FindAllStringSubmatch(resourceInput, -1)
		pals := palKeyword.FindAllStringSubmatch(resourceInput, -1)
		if len(procs)+len(pals) > 1 {
			return 0, 0, fmt.Errorf("%s: 중복 PAL 설정을 정리하세요", s.Input)
		}
		if len(procs) == 1 {
			p, _ = strconv.Atoi(procs[0][1])
		}
		if len(pals) == 1 {
			p, _ = strconv.Atoi(pals[0][1])
		}
		mem := maxcorePattern.FindAllStringSubmatch(inp, -1)
		if len(mem) != 1 {
			return 0, 0, fmt.Errorf("%s: %%maxcore를 한 번 명시하세요 (코어당 MB)", s.Input)
		}
		m, _ := strconv.Atoi(mem[0][1])
		if p < 1 || p > 65536 || m < 1 || m > 10000000 {
			return 0, 0, fmt.Errorf("CPU/RAM 값이 올바르지 않습니다")
		}
		// ORCA maxcore is per core and is not a hard RSS cap. Reserve 25%% overhead.
		estimate := (int64(p)*int64(m)*5 + 3) / 4
		if estimate > 1000000000 {
			return 0, 0, fmt.Errorf("RAM 요청이 너무 큽니다")
		}
		if p > cpu {
			cpu = p
		}
		if int(estimate) > ram {
			ram = int(estimate)
		}
	}
	return
}
func validLimits(l QueueLimits) error {
	if l.Concurrency < 1 || l.Concurrency > 64 || l.CPU < 1 || l.CPU > runtime.NumCPU() || l.RAMMB < 128 || l.RAMMB > 1000000000 {
		return fmt.Errorf("동시 실행은 1–64개, CPU는 1–%d개, RAM은 128MB 이상으로 설정하세요", runtime.NumCPU())
	}
	return nil
}
func newJobQueue(a *App, path string) *JobQueue {
	q := &JobQueue{app: a, path: path, Jobs: []*QueueEntry{}, Limits: QueueLimits{1, runtime.NumCPU(), 8192}, Paused: true}
	b, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(b, q); err != nil {
			q.Error = "Queue 파일을 읽지 못했습니다. 원본을 보존했습니다: " + err.Error()
			q.Paused = true
			return q
		}
		q.Paused = true // No automatic calculation on application restart.
		recovered := false
		for _, e := range q.Jobs {
			if e.State == "Running" {
				recovered = true
				e.State = "Interrupted"
				if e.Job != nil {
					e.Job.State = "interrupted"
					e.Job.RecoveredAt = time.Now().UTC().Format(time.RFC3339)
					e.Job.Finished = e.Job.RecoveredAt
					e.Job.Message = "프로그램이 종료되어 중단됐습니다. 완료 단계는 보존됩니다."
				}
			}
		}
		if recovered { _ = q.saveLocked() }
	} else if !os.IsNotExist(err) {
		q.Error = err.Error()
	}
	return q
}
func queueID() string {
	b := make([]byte, 12)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func (q *JobQueue) snapshotLocked() {
	defer func() { q.BatchETA = q.batchETA() }()
	for _, e := range q.Jobs {
		if e.worker != nil {
			e.worker.mu.Lock()
			j := *e.worker.job
			j.CompletedStages = append([]string(nil), j.CompletedStages...)
			e.worker.mu.Unlock()
			e.Job = &j
			e.ETA = q.app.currentETA(&j)
		}
	}
}
func (q *JobQueue) saveLocked() error {
	q.snapshotLocked()
	if q.Error != "" {
		return fmt.Errorf("Queue 저장 중단: %s", q.Error)
	}
	b, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(q.path), 0700); err == nil {
		err = os.WriteFile(q.path+".tmp", b, 0600)
	}
	if err == nil {
		err = os.Rename(q.path+".tmp", q.path)
	}
	if err != nil {
		q.Error = "Queue 저장 실패: " + err.Error()
		q.Paused = true
	}
	return err
}
func (q *JobQueue) activeLocked() bool {
	for _, e := range q.Jobs {
		if e.worker != nil || e.State == "Pending" {
			return true
		}
	}
	return false
}
func (a *App) queueBusy() bool {
	if a.queue == nil {
		return false
	}
	a.queue.mu.Lock()
	defer a.queue.mu.Unlock()
	return a.queue.activeLocked()
}
func (q *JobQueue) scheduleAutoRetryLocked() {
 if q.autoRetry { return }
 q.autoRetry=true
 time.AfterFunc(10*time.Second,func(){q.mu.Lock();defer q.mu.Unlock();q.autoRetry=false;q.dispatchLocked()})
}
func (q *JobQueue) dispatchLocked() {
	if q.Paused || q.Error != "" {
		return
	}
	cpu, ram, n := 0, 0, 0
	launchedRAM:=0
	for _, e := range q.Jobs {
		if e.worker != nil {
			cpu += e.CPU
			ram += e.RAMMB
			n++
		}
	}
	for _, e := range q.Jobs {
		if e.State != "Pending" {e.WaitReason="";continue}
		if e.Held {e.WaitReason="사용자 보류";continue}
		if n >= q.Limits.Concurrency {e.WaitReason="동시 실행 슬롯 대기";continue}
		if cpu>=q.Limits.CPU {e.WaitReason="CPU 예약 반환 대기";continue}
		if e.AutoResources {
			sys:=q.probeResources()
			// A newly spawned ORCA process may not have allocated its memory
			// when the next live sample is obtained. Account for reservations
			// made in this dispatch pass (conservative if allocation already began).
			sys.BudgetMB=max(0,sys.BudgetMB-launchedRAM)
			if e.AutoEligible && !e.ReviewedInput && e.Job==nil {
				waiting:=0
				for _, candidate:=range q.Jobs {
					if candidate.State=="Pending" && !candidate.Held && candidate.AutoEligible && !candidate.ReviewedInput && candidate.Job==nil {waiting++}
				}
				req,c,r,err:=replanPendingAllocation(e.Request,q.Limits.CPU-cpu,q.Limits.RAMMB-ram,q.Limits.Concurrency-n,waiting,sys)
				if err!=nil {e.WaitReason=err.Error();q.scheduleAutoRetryLocked();continue}
				e.Request,e.CPU,e.RAMMB=req,c,r
			}
			if !sys.Supported || e.RAMMB > sys.BudgetMB {
				if sys.Supported {
					e.WaitReason=fmt.Sprintf("가용 물리 RAM 대기 · 필요 %d MB / 가용 예산 %d MB", e.RAMMB,sys.BudgetMB)
				} else {e.WaitReason="가용 물리 RAM 확인 대기"}
				q.scheduleAutoRetryLocked();continue
			}
		}
		if cpu+e.CPU>q.Limits.CPU || ram+e.RAMMB>q.Limits.RAMMB {e.WaitReason=fmt.Sprintf("CPU/RAM 예약 반환 대기 · 필요 %d CPU / %d MB, 잔여 %d CPU / %d MB",e.CPU,e.RAMMB,q.Limits.CPU-cpu,q.Limits.RAMMB-ram);continue}
		q.app.mu.Lock()
		cfg := q.app.cfg
		legacy := q.app.job != nil && q.app.job.State == "running"
		q.app.mu.Unlock()
		if legacy || cfgUpdating(q.app) {
			e.WaitReason="단일 계산 또는 업데이트 종료 대기";return
		}
		e.WaitReason=""
		if err := q.prepareLocked(e, cfg); err != nil {
			e.State = "Failed"
			e.Job = &Job{State: "failed", Message: err.Error()}
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		e.cancel = cancel
		worker := &App{history: q.app.history, job: e.Job, reviewedEngine: e.Engine, outbox: q.app.outputs()}
		e.worker = worker
		e.State = "Running"
		e.Job.State = "running"
		e.Job.Started = time.Now().Format(time.RFC3339)
		e.Job.Finished = ""
		worker.onChange = func() { q.mu.Lock(); defer q.mu.Unlock(); _ = q.saveLocked() }
		n++
		cpu += e.CPU
		ram += e.RAMMB
		launchedRAM+=e.RAMMB
		if err := q.saveLocked(); err != nil {
			cancel()
			e.worker = nil
			e.State = "Interrupted"
			return
		}
		go func(e *QueueEntry, w *App) {
			w.runJob(ctx, cfg.ORCAExe, e.Request, w.job)
			q.mu.Lock()
			defer q.mu.Unlock()
			q.snapshotLocked()
			switch e.Job.State {
			case "completed":
				e.State = "Completed"
			case "stopped", "interrupted":
				e.State = "Interrupted"
			default:
				e.State = "Failed"
			}
			e.worker = nil
			e.cancel = nil
			q.writeBatchLocked()
			_ = q.saveLocked()
			q.dispatchLocked()
		}(e, worker)
	}
	_ = q.saveLocked()
}
func (q *JobQueue) prepareLocked(e *QueueEntry, cfg Config) error {
	if cfg.ORCAExe == "" {
		return fmt.Errorf("ORCA 실행 파일 경로를 저장하세요")
	}
	fi, err := os.Stat(cfg.ORCAExe)
	if err != nil || fi.IsDir() {
		return fmt.Errorf("ORCA 실행 파일이 없습니다")
	}
	if e.Job != nil && e.Job.Folder != "" {
		return nil
	}
	e.Request = normalizeORCARequest(e.Request)
	if err = os.MkdirAll(cfg.WorkRoot, 0755); err != nil {
		return err
	}
	folder, err := os.MkdirTemp(cfg.WorkRoot, safeLabel(e.Label)+"_")
	if err != nil {
		return err
	}
	for _, f := range e.Request.Files {
		if err = os.WriteFile(filepath.Join(folder, f.Name), f.bytes(), 0600); err != nil {
			return err
		}
	}
	if err:=writeHATMapping(folder,e.Request);err!=nil{return err}
	e.Job = &Job{ID: e.ID, Folder: folder, StageCount: len(e.Request.Stages)}
	atoms := xyzAtomCount(filepath.Join(folder, e.Request.Stages[0].Source))
	for _, s := range e.Request.Stages {
		e.Job.stageKeys = append(e.Job.stageKeys, signatureForStage(folder, s, atoms))
	}
	return nil
}

// pauseForQuit persists pending jobs without starting them on the next launch.
// Running workers must be stopped explicitly before exiting the native UI.
func (q *JobQueue) pauseForQuit() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.Jobs {
		if e.worker != nil {
			return fmt.Errorf("실행 중인 Queue 작업을 먼저 중단하세요")
		}
	}
	previous := q.Paused
	q.Paused = true
	if err := q.saveLocked(); err != nil {
		q.Paused = previous
		return err
	}
	return nil
}

func (q *JobQueue) action(id, action string) error {
	return q.actionFrom(id, action, "")
}

func (q *JobQueue) actionFrom(id, action, from string) (actionErr error) {
	if from != "" && action != "retry" {
		return fmt.Errorf("시작 단계는 재시작 요청에서만 지정할 수 있습니다")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if action == "pause" {
		q.Paused = true
		return q.saveLocked()
	}
	if action == "resume" {
		if cfgUpdating(q.app) {
			return fmt.Errorf("업데이트 적용 중입니다")
		}
		if err := q.saveLocked(); err != nil {
			return err
		}
		q.Paused = false
		q.dispatchLocked()
		return q.saveLocked()
	}
	if action == "stopAll" {
		q.Paused = true
		for _, e := range q.Jobs {
			if e.cancel != nil {
				e.cancel()
			}
			if e.State == "Pending" {
				e.Held = true
			}
		}
		return q.saveLocked()
	}
	// History cleanup only removes persisted queue entries. Result folders and
	// running/pending tasks are never deleted or cancelled by these actions.
	if action == "remove" || action == "clearFailed" || action == "clearCompleted" || action == "clearAll" {
		if action == "remove" && id == "" {
			return fmt.Errorf("삭제할 Job ID가 없습니다")
		}
		remaining := make([]*QueueEntry, 0, len(q.Jobs))
		removed, found := 0, false
		for _, e := range q.Jobs {
			terminal := e.worker == nil && e.cancel == nil && (e.State == "Failed" || e.State == "Interrupted" || e.State == "Cancelled" || e.State == "Completed")
			matched := false
			switch action {
			case "remove":
				if e.ID == id {
					found = true
					if !terminal {
						return fmt.Errorf("대기 또는 실행 중인 작업은 삭제할 수 없습니다. 먼저 취소하거나 완료하세요")
					}
					matched = true
				}
			case "clearFailed":
				matched = terminal && (e.State == "Failed" || e.State == "Interrupted" || e.State == "Cancelled")
			case "clearCompleted":
				matched = terminal && e.State == "Completed"
			case "clearAll":
				matched = terminal
			}
			if matched {
				removed++
			} else {
				remaining = append(remaining, e)
			}
		}
		if action == "remove" && !found {
			return fmt.Errorf("Job을 찾을 수 없습니다")
		}
		if removed == 0 {
			return nil
		}
		original := q.Jobs
		q.Jobs = remaining
		if err := q.saveLocked(); err != nil {
			q.Jobs = original
			return err
		}
		return nil
	}
	for i, e := range q.Jobs {
		if e.ID != id {
			continue
		}
		switch action {
		case "cancel":
			if e.cancel != nil {
				e.cancel()
			} else if e.State == "Pending" {
				e.State = "Cancelled"
			} else {
				return fmt.Errorf("대기 또는 실행 작업만 취소할 수 있습니다")
			}
		case "hold":
			if e.State != "Pending" {
				return fmt.Errorf("대기 작업만 보류할 수 있습니다")
			}
			e.Held = true
		case "release":
			e.Held = false
		case "retry":
			if e.worker != nil || (e.State != "Failed" && e.State != "Interrupted" && e.State != "Cancelled") {
				return fmt.Errorf("실패·중단·취소 작업만 재시작할 수 있습니다")
			}
			var completedPrefix []string
			if e.Job != nil {
				completedPrefix = e.Job.CompletedStages
			}
			if from != "" {
				index := -1
				for i, stage := range e.Request.Stages {
					if stage.Input == from {index=i;break}
				}
				if index < 0 || index > len(completedPrefix) {
					return fmt.Errorf("검증된 선행 단계가 없거나 시작 단계가 잘못됐습니다")
				}
				for i:=0;i<index;i++ {
					if completedPrefix[i]!=e.Request.Stages[i].Input {return fmt.Errorf("선행 단계의 완료 순서가 일치하지 않습니다")}
				}
				completedPrefix=completedPrefix[:index]
			}
			// A completed stage can only be resumed with its original resources.
            // Reject impossible retries instead of leaving them pending forever.
            if (e.ReviewedInput || !e.AutoEligible || (e.Job!=nil&&e.Job.Folder!=""))&&(e.CPU>q.Limits.CPU||e.RAMMB>q.Limits.RAMMB){
                return fmt.Errorf("기존 Job의 CPU/RAM 예약이 현재 Queue 예산보다 큽니다. 새 Batch로 등록하세요")
            }
            for _,other:=range q.Jobs{
                if other!=e&&(other.worker!=nil||other.State=="Pending")&&other.AutoResources!=e.AutoResources{
                    return fmt.Errorf("현재 Queue와 자동/수동 자원 모드가 다른 Job은 재시작할 수 없습니다")
                }
            }
            if e.Job != nil && e.Job.Folder!="" {
				// Retry in a new folder; copy completed stages and all their artifacts. Never truncate old results.
				old := e.Job
				oldState, oldHeld := e.State, e.Held
				oldAttempts := e.PreviousAttempts
				defer func() {
					if actionErr != nil {
						e.Job = old
						e.State = oldState
						e.Held = oldHeld
						e.PreviousAttempts = oldAttempts
					}
				}()
				// Validate original XYZ and INP files as well: reusing edited
				// geometries would invalidate the completed stages on retry.
				for _, f := range e.Request.Files {
					b, err := os.ReadFile(filepath.Join(old.Folder, f.Name))
					if err != nil || !bytes.Equal(b, f.bytes()) {
						return fmt.Errorf("원본 XYZ/INP가 변경됐습니다. 수정된 계산은 새 Job으로 등록하세요: %s", f.Name)
					}
				}
				e.Job = nil
				q.app.mu.Lock()
				cfg := q.app.cfg
				q.app.mu.Unlock()
				if err := q.prepareLocked(e, cfg); err != nil {
					e.Job = old
					return err
				}
				entries, err := os.ReadDir(old.Folder)
				if err != nil {
					e.Job = old
					return err
				}
				// Copy only artifacts from completed stages. Failed stages
				// may leave stale GBW/HESS/CIS files that ORCA can reuse.
				// The new directory already contains validated original inputs.
				inputs := map[string]bool{}
				completed := map[string]bool{}
				for _, f := range e.Request.Files {
					inputs[strings.ToLower(f.Name)] = true
				}
				for _, name := range completedPrefix {
					completed[strings.ToLower(name)] = true
				}
				for _, f := range entries {
					if !f.Type().IsRegular() || !safeName(f.Name()) {
						continue
					}
					name := strings.ToLower(f.Name())
					if inputs[name] {
						continue
					}
					// Longest-stem match prevents "step_2" from accidentally
					// taking files belonging to "step_2_extra".
					match, longest := -1, -1
					for i, st := range e.Request.Stages {
						stem := strings.ToLower(strings.TrimSuffix(st.Input, filepath.Ext(st.Input)))
						if len(stem) > longest && (strings.HasPrefix(name, stem+".") || strings.HasPrefix(name, stem+"_")) {
							match, longest = i, len(stem)
						}
					}
					if match < 0 || !completed[strings.ToLower(e.Request.Stages[match].Input)] {
						continue
					}
					src, dst := filepath.Join(old.Folder, f.Name()), filepath.Join(e.Job.Folder, f.Name())
					from, err := os.Open(src)
					if err != nil {
						return err
					}
					to, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
					if err != nil {
						from.Close()
						return err
					}
					_, copyErr := io.Copy(to, from)
					closeErr := to.Close()
					from.Close()
					if copyErr != nil {
						return copyErr
					}
					if closeErr != nil {
						return closeErr
					}
				}
				e.Job.CompletedStages = append([]string(nil), completedPrefix...)
				e.PreviousAttempts = append(e.PreviousAttempts, *old)
			}
			// Failed before creating a working folder: no artifacts to reuse.
			if e.Job!=nil&&e.Job.Folder=="" {e.Job=nil}
			e.State = "Pending"
			e.Held = false
		case "up":
			if e.State != "Pending" {
				return fmt.Errorf("대기 작업만 이동할 수 있습니다")
			}
			if i > 0 {
				q.Jobs[i-1], q.Jobs[i] = q.Jobs[i], q.Jobs[i-1]
			}
		case "down":
			if e.State != "Pending" {
				return fmt.Errorf("대기 작업만 이동할 수 있습니다")
			}
			if i+1 < len(q.Jobs) {
				q.Jobs[i+1], q.Jobs[i] = q.Jobs[i], q.Jobs[i+1]
			}
		case "reveal":
			if e.Job == nil || e.Job.Folder == "" {
				return fmt.Errorf("결과 폴더가 없습니다")
			}
			return revealFolder(e.Job.Folder)
		default:
			return fmt.Errorf("지원하지 않는 Queue 동작")
		}
		if err := q.saveLocked(); err != nil {
			return err
		}
		q.dispatchLocked()
		return nil
	}
	return fmt.Errorf("Job을 찾을 수 없습니다")
}
func (a *App) queueRoute(w http.ResponseWriter, r *http.Request) {
	q := a.queue
	if q == nil {
		fail(w, 503, "Queue를 사용할 수 없습니다")
		return
	}
	switch r.URL.Path {
	case "/api/queue/monitor":
        if r.Method != "GET" {fail(w,405,"Method not allowed");return}
        respond(w,200,systemUsage())
    case "/api/queue/resources":
		if r.Method != "GET" { fail(w,405,"Method not allowed"); return }
		respond(w,200,q.probeResources())
	case "/api/queue/project":
		q.projectRoute(w,r)
	case "/api/queue/action":
		if r.Method != "POST" {
			fail(w, 405, "Method not allowed")
			return
		}
		var x struct {
			ID     string `json:"id"`
			Action string `json:"action"`
			From string `json:"from,omitempty"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&x) != nil {
			fail(w, 400, "잘못된 요청")
			return
		}
		if err := q.actionFrom(x.ID, x.Action, x.From); err != nil {
			fail(w, 400, err.Error())
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	case "/api/queue/report", "/api/queue/results", "/api/queue/diagnosis":
		if r.Method != "GET" {
			fail(w, 405, "Method not allowed")
			return
		}
		q.mu.Lock()
		path := ""
		for _, e := range q.Jobs {
			if e.ID == r.URL.Query().Get("id") && e.Job != nil && e.Job.Folder!="" {
				name := "analysis.txt"
				if r.URL.Path == "/api/queue/results" {
					name = "results.json"
				}
				if r.URL.Path == "/api/queue/diagnosis" {name="FAILURE_ANALYSIS.txt"}
				path = filepath.Join(e.Job.Folder, name)
			}
		}
		q.mu.Unlock()
		if path == "" {
			fail(w, 404, "보고서가 없습니다")
			return
		}
		b, err := os.ReadFile(path)
		if err != nil {
			fail(w, 404, "보고서가 없습니다")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.URL.Path == "/api/queue/results" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Write(b)
	case "/api/queue/export":
		if r.Method != "GET" {
			fail(w, 405, "Method not allowed")
			return
		}
		q.mu.Lock()
		defer q.mu.Unlock()
		q.snapshotLocked()
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Query().Get("format") {
		case "", "csv":
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=batch_results.csv")
			q.exportLocked(w)
		case "txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=batch_summary.txt")
			q.exportHumanTextLocked(w)
		default:
			fail(w, 400, "지원하는 보고서 형식은 csv 또는 txt입니다")
		}
	case "/api/queue/draft":
		q.batchDraftRoute(w,r)
	case "/api/queue", "/api/queue/preflight":
		if r.Method == "GET" && r.URL.Path == "/api/queue" {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.snapshotLocked()
			respond(w, 200, q)
			return
		}
		if r.Method != "POST" {
			fail(w, 405, "Method not allowed")
			return
		}
		var x queueSubmitRequest
		if json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&x) != nil {
			fail(w, 400, "입력을 읽지 못했습니다")
			return
		}
		if len(x.Jobs) == 0 || len(x.Jobs) > 100 {
			fail(w, 400, "Batch는 1–100개 분자여야 합니다")
			return
		}
		q.mu.Lock()
		defer q.mu.Unlock()
		active:=q.activeLocked()
		previewing:=x.Review&&r.URL.Path=="/api/queue/preflight"
		submitting:=x.Review&&r.URL.Path=="/api/queue"
		if previewing {q.review=nil}
		var engine reviewedEngine
		var engineError error
		if x.Review {
			q.app.mu.Lock()
			path := q.app.cfg.ORCAExe
			q.app.mu.Unlock()
			engine, engineError = identifyEngine(path)
		}
		var digest [32]byte
		if x.Review {digest=x.fingerprint()}
		if submitting {
			review:=q.review
			if review==nil||engineError!=nil||review.Engine!=engine||x.Approval!=review.Token||digest!=review.Digest||
				review.Active!=active||(active&&review.QueueLimits!=q.Limits) {
				fail(w,409,"Batch 설정 또는 Queue 상태가 변경됐습니다. 최종 INP를 다시 검토하세요.")
				return
			}
		}
		if active&&!x.Append{fail(w,409,"실행·대기 작업이 있습니다. 기존 Queue에 추가를 선택하세요");return}
		if active {
			if x.Auto!=nil {
				if x.Limits.CPU!=q.Limits.CPU{fail(w,409,"기존 Queue와 전체 CPU 예산이 같아야 합니다");return}
				for _,e:=range q.Jobs{
					if (e.worker!=nil||e.State=="Pending")&&!e.AutoResources{fail(w,409,"수동 Queue에는 자동 모드 작업을 추가할 수 없습니다");return}
				}
			}else{
				if x.Limits!=q.Limits{fail(w,409,"기존 Queue의 CPU/RAM/동시 실행 예산과 일치해야 합니다");return}
				for _,e:=range q.Jobs{
					if (e.worker!=nil||e.State=="Pending")&&e.AutoResources{fail(w,409,"자동 Queue에는 수동 모드 작업을 추가할 수 없습니다");return}
				}
			}
		}
		if submitting {
			x.Jobs,x.Limits=q.review.Jobs,q.review.Limits
		} else {
			for i,req:=range x.Jobs {x.Jobs[i]=normalizeORCARequest(req)}
		}
		if x.Auto != nil && !submitting {
			sys:=q.probeResources()
			// An explicit append joins the existing reservation envelope.
			// Current low free RAM may delay launch, not prevent queueing.
			if active&&sys.Supported{sys.BudgetMB=q.Limits.RAMMB}
			jobs,limits,err := planAutoResources(x.Jobs,x.Auto.Eligible,x.Limits.CPU,sys)
			if err != nil { fail(w,400,err.Error()); return }
			x.Jobs,x.Limits=jobs,limits
			if active{
                x.Limits=q.Limits
                activeCount:=0
                for _,e:=range q.Jobs{if e.worker!=nil||e.State=="Pending"{activeCount++}}
                x.Limits.Concurrency=max(q.Limits.Concurrency,min(autoParallelCap,q.Limits.CPU,q.Limits.RAMMB/(autoMinimumMaxCore*5/4),activeCount+len(x.Jobs)))
            }
		}
		if err:=validLimits(x.Limits); err!=nil { fail(w,400,err.Error());return }
		reports := []PreflightReport{}
		allocations := []allocationView{}
		entries := []*QueueEntry{}
		valid := true
		for i, req := range x.Jobs {
			p := preflight(req)
			if req.HATRestart!=nil{p.OK=false;p.Errors=append(p.Errors,"HAT 재시작은 Calculation에서 실행하세요")}
			cpu, ram, err := resources(req)
			if err != nil {
				p.OK = false
				p.Errors = append(p.Errors, err.Error())
			}
			if cpu > x.Limits.CPU || ram > x.Limits.RAMMB {
				p.OK = false
				p.Errors = append(p.Errors, "작업 CPU/RAM 예약량이 전체 예산보다 큽니다 (RAM은 25% 여유 포함)")
			}
			if !p.OK {
				valid = false
			}
			reports = append(reports, p)
			automatic := x.Auto != nil && x.Auto.Eligible[i]
			allocations=append(allocations,allocationView{Label:req.Label,CPU:cpu,RAMMB:ram,Automatic:automatic})
			entries = append(entries, &QueueEntry{ID: queueID(), Label: req.Label, State: "Pending", Request: req, CPU: cpu, RAMMB: ram, AutoResources: x.Auto != nil, AutoEligible: automatic, ReviewedInput: submitting, Engine: engine})
		}
		if r.URL.Path == "/api/queue/preflight" {
			result:=map[string]interface{}{"ok": valid, "reports": reports, "limits":x.Limits, "allocations":allocations}
			if previewing {
				result["preview"]=queuePreview(x.Jobs)
				if engineError != nil {
					valid = false
					result["ok"] = false
					result["engineError"] = engineError.Error()
				} else { result["engine"] = engine }
				if valid {
					q.review=&queueReview{Token:queueID(),Digest:digest,Jobs:x.Jobs,Limits:x.Limits,Active:active,QueueLimits:q.Limits,Engine:engine}
					result["approval"]=q.review.Token
				}
			}
			respond(w,200,result)
			return
		}
		if !valid {
			respond(w, 400, map[string]interface{}{"error": "전체 Batch Preflight를 통과해야 합니다", "reports": reports})
			return
		}
		if q.Error != "" {
			fail(w, 500, q.Error)
			return
		}
		if len(q.Jobs)+len(entries) > 1000 {
			fail(w, 400, "Queue 최대 1000개입니다")
			return
		}
		if cfgUpdating(q.app) {
			fail(w, 409, "업데이트 적용 중입니다")
			return
		}
		q.app.mu.Lock()
		legacy := q.app.job != nil && q.app.job.State == "running"
		q.app.mu.Unlock()
		if legacy {
			fail(w, 409, "단일 계산이 실행 중입니다")
			return
		}
		previousJobs,previousLimits:=q.Jobs,q.Limits
		q.Limits = x.Limits
		q.Jobs = append(q.Jobs, entries...)
		if !active{q.Paused=false}
		if err := q.saveLocked(); err != nil {
			q.Jobs,q.Limits=previousJobs,previousLimits
			fail(w, 500, err.Error())
			return
		}
		if submitting {q.review=nil}
		q.dispatchLocked()
		for i,e:=range entries {allocations[i].CPU=e.CPU;allocations[i].RAMMB=e.RAMMB}
		respond(w, 200, map[string]interface{}{"ok": true,"limits":x.Limits,"allocations":allocations})
	default:
		http.NotFound(w, r)
	}
}

// Prefix spreadsheet formula characters in untrusted labels and paths.
func csvSafe(s string) string {
	if strings.ContainsAny(strings.TrimLeft(s, " \t\r\n")[:min(1, len(strings.TrimLeft(s, " \t\r\n")))], "=+-@") {
		return "'" + s
	}
	return s
}
// batchStageAnalysis reads only this Job's OUT and INP. Never infer calculated
// results from the Queue state or from another molecule's stage.
func batchStageAnalysis(e *QueueEntry, stage Stage) (OrcaAnalysis, bool) {
 if e.Job==nil||e.Job.Folder=="" {return OrcaAnalysis{},false}
 input,err:=os.ReadFile(filepath.Join(e.Job.Folder,stage.Input))
 if err!=nil {return OrcaAnalysis{},false}
 stem:=strings.TrimSuffix(stage.Input,filepath.Ext(stage.Input))
 out,err:=os.Open(filepath.Join(e.Job.Folder,stem+".out"))
 if err!=nil {return OrcaAnalysis{},false}
 defer out.Close()
 result,err:=ParseOrcaOutput(out,stem+".out",string(input))
 return result,err==nil&&result.Found
}

func batchEnergyCSV(v *float64) string {
 if v==nil||!isFinite(*v) {return "Not calculated"}
 return strconv.FormatFloat(*v,'g',16,64)
}

func batchRootCSV(roots []ExcitedRoot,kind string)(kcal,eV string){
 kcal,eV="Not calculated","Not calculated"
 for _,root:=range roots {
  label:=strings.ToLower(root.Kind)
  if root.Root!=1||!strings.HasPrefix(label,kind)||!isFinite(root.EV){continue}
  return strconv.FormatFloat(root.EV*ehToKcal/ehToEV,'f',3,64),
         strconv.FormatFloat(root.EV,'f',4,64)
 }
 return
}

func (q *JobQueue) exportLocked(out io.Writer) {
 c:=csv.NewWriter(out)
 defer c.Flush()
 _=c.Write([]string{
  "Molecule","Status","Stage","Method","Charge","Multiplicity","Geometry",
  "Electronic_Eh","Gibbs_Eh","Spin_population","Folder","Message",
  "Stage_Status","ORCA_Normal","SCF_Converged","Geometry_Optimized",
  "Imaginary_Frequencies","S2","Enthalpy_Eh","ZPE_Correction_Eh",
  "Vertical_S1_kcal_mol","Vertical_S1_eV","Vertical_T1_kcal_mol","Vertical_T1_eV",
  "Temperature_K","Warnings",
 })
 for _,e:=range q.Jobs {
  for _,stage:=range e.Request.Stages {
   row:=[]string{csvSafe(e.Label),e.State,csvSafe(stage.Name),"Unavailable",
    "Not calculated","Not calculated",csvSafe(stage.Source),
    "Not calculated","Not calculated","Not calculated","","",
    "Not calculated","Not calculated","Not calculated","Not calculated",
    "Not calculated","Not calculated","Not calculated","Not calculated",
    "Not calculated","Not calculated","Not calculated","Not calculated",
    "Not calculated",""}
   if e.Job!=nil {
    row[10]=csvSafe(e.Job.Folder)
    row[11]=csvSafe(e.Job.Message)
   }
   if a,ok:=batchStageAnalysis(e,stage);ok {
    row[3]=csvSafe(a.Method)
    row[4]=strconv.Itoa(a.Charge)
    if a.Multiplicity>0 {row[5]=strconv.Itoa(a.Multiplicity)}
    if a.Geometry!="" {row[6]=csvSafe(a.Geometry)}
    row[12]=a.Status
    row[13]=strconv.FormatBool(a.Normal)
    row[14]=strconv.FormatBool(a.SCFConverged)
    if stage.Opt {row[15]=strconv.FormatBool(a.Optimized)}
    if a.ImaginaryCount!=nil {row[16]=strconv.Itoa(*a.ImaginaryCount)}
    row[17]=batchEnergyCSV(a.S2)
    if a.Temperature!=nil&&isFinite(*a.Temperature){
     row[24]=strconv.FormatFloat(*a.Temperature,'f',2,64)
    }
    if len(a.Warnings)>0 {row[25]=csvSafe(strings.Join(a.Warnings," | "))}
    // Incomplete or unconverged OUT must not appear as a completed
    // numeric research result; the raw OUT remains accessible.
    if a.Normal&&a.SCFConverged&&( !stage.Opt||a.Optimized) {
     row[7]=batchEnergyCSV(a.Electronic)
     row[8]=batchEnergyCSV(a.Gibbs)
     row[18]=batchEnergyCSV(a.Enthalpy)
     row[19]=batchEnergyCSV(a.ZPE)
     row[20],row[21]=batchRootCSV(a.Roots,"s")
     row[22],row[23]=batchRootCSV(a.Roots,"t")
     if len(a.Populations)>0 {
      b,err:=json.Marshal(a.Populations)
      if err==nil {row[9]=string(b)}
     }
    } else {
     row[7]="Failed";row[8]="Failed"
    }
   }
   _=c.Write(row)
  }
 }
}

func cfgUpdating(a *App) bool { a.mu.Lock(); defer a.mu.Unlock(); return a.updating }
