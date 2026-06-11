# Smart Task Reassignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement smart task reassignment so a worker can decline an assigned task, triggering automatic re-matching from a pre-computed snapshot until the task exhausts all candidates or reaches 3 reassignments, at which point the task is marked failed.

**Architecture:** task-service owns task state and publishes offer.declined/task.failed via outbox; matching-service holds a per-task candidate snapshot taken once at task.created and dispatches the next candidate on offer.declined; notification-service sends notifications on match.found and task.failed; api-gateway extracts worker_id from JWT and forwards DeclineOffer to task-service.

**Tech Stack:** Go, gRPC/protobuf (buf), NATS pub/sub, in-memory repositories with sync.Mutex, outbox pattern, Clean Architecture / DDD.

---

## Conformance Table

| Archplan Element | Coding Task | Test |
|---|---|---|
| `city_id` field on Task proto + CreateTaskRequest | Task 1 (proto) + Task 2 (domain) | Task 4: TestEC006_CreateTaskMissingCityID |
| DeclineOffer RPC on TaskService proto | Task 1 (proto) | Task 6: TestEC002_WrongWorkerDeclines |
| DeclineOffer RPC on GatewayService proto | Task 1 (proto) | Task 20: handler test |
| `task.created` payload extended with `city_id`, `client_id` | Task 4 (usecase) | implicit via integration |
| offer.declined outbox event | Task 3 (repo DeclineAndPublish) | Task 4: TestEC013_StatusResetToOpen |
| task.failed outbox event | Task 3 (repo UpdateWithEvent) | Task 4: TestEC012_LimitExceeded |
| declined_set dedup (task_id+worker_id) | Task 3 (repo DeclineAndPublish) | Task 4: TestEC011_DuplicateDecline |
| reassignment_count 0,1,2→reassign; 3→fail | Task 4 (usecase DeclineOffer) | Task 4: TestEC012_LimitExceeded |
| match.found subscriber in task-service | Task 5 (subscriber) | Task 5: TestEC004_DuplicateMatchFoundIdempotent |
| match.exhausted subscriber in task-service | Task 5 (subscriber) | Task 4: TestEC001_NoInitialCandidates |
| WorkerInfo.CityID in matching-service | Task 7 (domain) | Task 10: TestEC005_WorkerMissingCityID |
| candidate snapshot taken once at task.created | Task 8 (repo) + Task 10 (usecase) | Task 10: TestEC009_EmptySnapshot |
| CreateAttemptPendingIfAbsent per-attempt dedup | Task 8 (repo) | Task 10: TestEC008_DuplicateOfferDeclined |
| GetCandidatesByTaskID for snapshot reuse | Task 8 (repo) | Task 10: TestEC007_SnapshotExhausted |
| match.exhausted published when snapshot empty | Task 10 (usecase) | Task 10: TestEC001_ZeroInitialCandidates |
| GeoDistanceProvider with 3s timeout + degraded fallback | Task 9 (geo gateway) | Task 10: geo tie-breaking |
| ProcessOfferDeclined dispatches next candidate | Task 10 (usecase) | Task 10: TestEC007_SnapshotExhausted |
| offer.declined subscriber in matching-service | Task 11 (subscriber) | Task 11: integration |
| MatchFoundEvent.ClientID + Attempt fields | Task 12 (domain) | Task 14: TestEC010_MissingClientID |
| task.failed subscriber in notification-service | Task 15 (subscriber) | Task 15: TestEC015_DuplicateTaskFailed |
| MatchID-only dedup (remove TaskID fallback) | Task 14 (usecase) | Task 14: TestEC014_NoTaskIDFallbackDedup |
| DeclineOffer HTTP POST /api/v1/tasks/{id}/decline-offer | Task 20 (http+main) | Task 20: route test |
| JWT worker_id extraction in api-gateway | Task 19 (grpc handler) | Task 19: handler test |
| EC-001: zero initial candidates → task.failed | Task 5 + Task 10 | TestEC001_NoInitialCandidates, TestEC001_ZeroInitialCandidates |
| EC-002: wrong worker declines | Task 4 | TestEC002_WrongWorkerDeclines |
| EC-003: decline on failed task | Task 4 | TestEC003_DeclineFailedTask |
| EC-004: duplicate match.found idempotent | Task 5 | TestEC004_DuplicateMatchFoundIdempotent |
| EC-005: worker missing city_id | Task 10 | TestEC005_WorkerMissingCityID |
| EC-006: create task missing city_id | Task 4 | TestEC006_CreateTaskMissingCityID |
| EC-007: snapshot exhausted | Task 10 | TestEC007_SnapshotExhausted |
| EC-008: duplicate offer.declined | Task 10 | TestEC008_DuplicateOfferDeclined |
| EC-009: empty snapshot | Task 10 | TestEC009_EmptySnapshot |
| EC-010: missing client_id in notification | Task 14 | TestEC010_MissingClientID |
| EC-011: duplicate DeclineOffer idempotent | Task 4 | TestEC011_DuplicateDecline |
| EC-012: limit exceeded → task.failed | Task 4 | TestEC012_LimitExceeded |
| EC-013: status reset to open | Task 4 | TestEC013_StatusResetToOpen |
| EC-014: no TaskID fallback dedup | Task 14 | TestEC014_NoTaskIDFallbackDedup |
| EC-015: duplicate task.failed | Task 15 | TestEC015_DuplicateTaskFailed |

## Method-Existence Gate (all verified ✓)

- `GetDistancesBatch` → `proto/geo/v1/geo.proto` ✓
- `SearchBySkills` → `proto/worker-facade/v1/facade.proto` ✓
- `Worker.city_id` (field 9) → `proto/worker-facade/v1/facade.proto` ✓
- geo-service port `50060` → `services/geo-service/CLAUDE.md` ✓
- `client_id` in task.created payload → `services/task-service/usecase/task.go:42` ✓

---

## Task 1: Proto patches — task.proto + gateway.proto

**Files:**
- Modify: `proto/task/v1/task.proto`
- Modify: `proto/api-gateway/v1/gateway.proto`
- Generated: `gen/task/v1/` and `gen/api-gateway/v1/` (via `make proto`)

- [ ] **Step 1: Patch task.proto**

Open `proto/task/v1/task.proto`. Add after the existing `Task` message, `CreateTaskRequest`, and existing RPCs:

```protobuf
// In CreateTaskRequest, add field 4:
message CreateTaskRequest {
  string description = 1;
  string client_id = 2;
  string city = 3;
  string city_id = 4;
}

// In Task message, add field 8:
message Task {
  string id = 1;
  string description = 2;
  string client_id = 3;
  string city = 4;
  string status = 5;
  string assigned_worker_id = 6;
  int32 reassignment_count = 7;
  string city_id = 8;
}

// Add new messages and RPC to TaskService:
message DeclineOfferRequest {
  string task_id = 1;
  string worker_id = 2;
  string reason = 3;
}

message DeclineOfferResponse {
  bool ok = 1;
}

// In service TaskService, add:
rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
```

- [ ] **Step 2: Patch gateway.proto**

Open `proto/api-gateway/v1/gateway.proto`. Add:

```protobuf
message DeclineOfferRequest {
  string task_id = 1;
  string worker_id = 2;
  string reason = 3;
}

message DeclineOfferResponse {
  bool ok = 1;
}

// In service GatewayService, add:
rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
```

- [ ] **Step 3: Run codegen**

```bash
make proto
```

Expected: exits 0, `gen/task/v1/` and `gen/api-gateway/v1/` updated with new types and server interfaces.

- [ ] **Step 4: Verify build**

```bash
go build ./...
```

Expected: compile errors in handler/grpc.go files since `TaskServiceServer` and `GatewayServiceServer` interfaces now have new methods. This is expected — we'll fix in Task 6 and Task 19.

- [ ] **Step 5: Commit proto only**

```bash
git add proto/task/v1/task.proto proto/api-gateway/v1/gateway.proto gen/
git commit -m "feat(proto): add DeclineOffer RPC and city_id field to task + gateway protos"
```

---

## Task 2: task-service domain — Task.CityID

**Files:**
- Modify: `services/task-service/domain/models.go`

- [ ] **Step 1: Add CityID to Task struct**

In `services/task-service/domain/models.go`, update the `Task` struct:

```go
type Task struct {
	ID               string
	Description      string
	ClientID         string
	City             string
	CityID           string
	Status           string
	AssignedWorkerID string
	ReassignmentCount int32
}
```

- [ ] **Step 2: Build**

```bash
go build ./services/task-service/...
```

Expected: OK (existing code just has an extra field available, no callers yet).

- [ ] **Step 3: Commit**

```bash
git add services/task-service/domain/models.go
git commit -m "feat(task-service): add CityID field to Task domain model"
```

---

## Task 3: task-service repository — DeclineAndPublish, UpdateTask, UpdateWithEvent

**Files:**
- Modify: `services/task-service/repository/memory.go`
- Modify: `services/task-service/usecase/task.go` (TaskRepository interface only)

- [ ] **Step 1: Extend TaskRepository interface in usecase/task.go**

In `services/task-service/usecase/task.go`, extend the `TaskRepository` interface:

```go
type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List() ([]*domain.Task, error)
	UpdateTask(task *domain.Task) error
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (alreadyDeclined bool, err error)
	PollEvents(limit int) ([]*domain.OutboxEvent, error)
	MarkPublished(ids []string) error
}
```

- [ ] **Step 2: Add declined_set and new methods to MemoryTaskRepository**

In `services/task-service/repository/memory.go`, add the `declinedSet` field and implement the new methods:

```go
type MemoryTaskRepository struct {
	mu         sync.Mutex
	tasks      map[string]*domain.Task
	outbox     []*domain.OutboxEvent
	seq        int
	evtSeq     int
	declinedSet map[string]bool
}

func NewMemoryTaskRepository() *MemoryTaskRepository {
	r := &MemoryTaskRepository{
		tasks:       make(map[string]*domain.Task),
		declinedSet: make(map[string]bool),
	}
	// existing seed code stays here
	return r
}
```

Add `UpdateTask`:

```go
func (r *MemoryTaskRepository) UpdateTask(task *domain.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	r.tasks[task.ID] = task
	return nil
}
```

Add `UpdateWithEvent`:

```go
func (r *MemoryTaskRepository) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	r.tasks[task.ID] = task
	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return nil
}
```

Add `DeclineAndPublish`:

```go
const declinedSetKeyFmt = "%s:%s"

func (r *MemoryTaskRepository) DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := fmt.Sprintf(declinedSetKeyFmt, taskID, workerID)
	if r.declinedSet[key] {
		return true, nil
	}
	if _, ok := r.tasks[taskID]; !ok {
		return false, domain.ErrNotFound
	}
	r.tasks[taskID] = updatedTask
	r.declinedSet[key] = true
	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return false, nil
}
```

Also add `ErrNotFound` to `services/task-service/domain/models.go` if not present:

```go
var ErrNotFound = errors.New("not found")
```

- [ ] **Step 3: Build**

```bash
go build ./services/task-service/...
```

Expected: OK.

- [ ] **Step 4: Run existing tests**

```bash
go test ./services/task-service/...
```

Expected: PASS (stub tests skip, existing tests pass).

- [ ] **Step 5: Commit**

```bash
git add services/task-service/repository/memory.go services/task-service/usecase/task.go services/task-service/domain/models.go
git commit -m "feat(task-service): add DeclineAndPublish, UpdateTask, UpdateWithEvent to repository"
```

---

## Task 4: task-service usecase — city_id validation + DeclineOffer

**Files:**
- Modify: `services/task-service/usecase/task.go`
- Modify: `services/task-service/usecase/task_decline_test.go`
- Modify: `services/task-service/usecase/task_test.go`

**NATS subjects and payload keys as constants** (per project rule: repeated string literals → constants):

```go
const (
	SubjectTaskCreated  = "task.created"
	SubjectOfferDeclined = "offer.declined"
	SubjectTaskFailed   = "task.failed"

	StatusOpen     = "open"
	StatusAssigned = "assigned"
	StatusFailed   = "failed"

	MaxReassignments = int32(3)
)
```

- [ ] **Step 1: Write failing tests (replace t.Skip bodies)**

Replace content of `services/task-service/usecase/task_decline_test.go`:

```go
package usecase_test

import (
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

// fakeRepo is a minimal in-memory repo for usecase tests.
type fakeRepo struct {
	tasks       map[string]*domain.Task
	outbox      []fakeEvent
	declinedSet map[string]bool
}

type fakeEvent struct {
	subject string
	payload []byte
}

func newFakeRepo(tasks ...*domain.Task) *fakeRepo {
	r := &fakeRepo{
		tasks:       make(map[string]*domain.Task),
		declinedSet: make(map[string]bool),
	}
	for _, t := range tasks {
		r.tasks[t.ID] = t
	}
	return r
}

func (r *fakeRepo) NextID() string { return "task-test" }
func (r *fakeRepo) CreateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.tasks[task.ID] = task
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return nil
}
func (r *fakeRepo) GetByID(id string) (*domain.Task, error) {
	t, ok := r.tasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return t, nil
}
func (r *fakeRepo) List() ([]*domain.Task, error) {
	var ts []*domain.Task
	for _, t := range r.tasks {
		ts = append(ts, t)
	}
	return ts, nil
}
func (r *fakeRepo) UpdateTask(task *domain.Task) error {
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	r.tasks[task.ID] = task
	return nil
}
func (r *fakeRepo) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	r.tasks[task.ID] = task
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return nil
}
func (r *fakeRepo) DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (bool, error) {
	key := taskID + ":" + workerID
	if r.declinedSet[key] {
		return true, nil
	}
	if _, ok := r.tasks[taskID]; !ok {
		return false, domain.ErrNotFound
	}
	r.tasks[taskID] = updatedTask
	r.declinedSet[key] = true
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return false, nil
}
func (r *fakeRepo) PollEvents(limit int) ([]*domain.OutboxEvent, error) { return nil, nil }
func (r *fakeRepo) MarkPublished(ids []string) error                    { return nil }

func assignedTask(id, workerID string, count int32) *domain.Task {
	return &domain.Task{
		ID:                id,
		Description:       "fix something",
		ClientID:          "client-1",
		City:              "Moscow",
		CityID:            "city-1",
		Status:            usecase.StatusAssigned,
		AssignedWorkerID:  workerID,
		ReassignmentCount: count,
	}
}

func TestEC001_NoInitialCandidates(t *testing.T) {
	// When match.exhausted is received for a task with Status=open and count=0,
	// task-service must set Status=failed and publish task.failed.
	task := &domain.Task{
		ID: "t1", ClientID: "c1", CityID: "city-1",
		Status: usecase.StatusOpen, ReassignmentCount: 0,
	}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	err := uc.HandleMatchExhausted("t1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusFailed {
		t.Errorf("expected status=failed, got %q", got.Status)
	}
	if len(repo.outbox) == 0 || repo.outbox[0].subject != usecase.SubjectTaskFailed {
		t.Error("expected task.failed outbox event")
	}
}

func TestEC002_WrongWorkerDeclines(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-B", "not interested")
	if err == nil {
		t.Fatal("expected error for wrong worker, got nil")
	}
}

func TestEC003_DeclineFailedTask(t *testing.T) {
	task := assignedTask("t1", "worker-A", 0)
	task.Status = usecase.StatusFailed
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err == nil {
		t.Fatal("expected error declining failed task, got nil")
	}
}

func TestEC011_DuplicateDecline(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	ok1, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("first decline error: %v", err)
	}
	if !ok1 {
		t.Error("expected ok=true on first decline")
	}
	evtCount := len(repo.outbox)

	ok2, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("duplicate decline error: %v", err)
	}
	if !ok2 {
		t.Error("expected ok=true on duplicate decline")
	}
	if len(repo.outbox) != evtCount {
		t.Error("duplicate decline must not emit additional outbox events")
	}
}

func TestEC012_LimitExceeded(t *testing.T) {
	// count == 3 means the 4th offer is being declined → task.failed
	repo := newFakeRepo(assignedTask("t1", "worker-A", 3))
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusFailed {
		t.Errorf("expected status=failed, got %q", got.Status)
	}
	if len(repo.outbox) == 0 || repo.outbox[0].subject != usecase.SubjectTaskFailed {
		t.Error("expected task.failed outbox event")
	}
}

func TestEC013_StatusResetToOpen(t *testing.T) {
	// count == 0: first decline → status reset to open, offer.declined published
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	ok, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected ok=true")
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusOpen {
		t.Errorf("expected status=open, got %q", got.Status)
	}
	if got.ReassignmentCount != 1 {
		t.Errorf("expected reassignment_count=1, got %d", got.ReassignmentCount)
	}
	if len(repo.outbox) == 0 {
		t.Fatal("expected outbox event")
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(repo.outbox[0].payload, &payload); err != nil {
		t.Fatalf("invalid payload: %v", err)
	}
	if repo.outbox[0].subject != usecase.SubjectOfferDeclined {
		t.Errorf("expected subject offer.declined, got %q", repo.outbox[0].subject)
	}
}
```

Replace content of `services/task-service/usecase/task_test.go`:

```go
package usecase_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

func TestEC006_CreateTaskMissingCityID(t *testing.T) {
	repo := newFakeRepo()
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.CreateTask("fix something", "client-1", "Moscow", "")
	if err == nil {
		t.Fatal("expected INVALID_ARGUMENT error for missing city_id, got nil")
	}
}
```

- [ ] **Step 2: Run tests to see RED**

```bash
go test ./services/task-service/usecase/...
```

Expected: FAIL — `DeclineOffer`, `HandleMatchExhausted`, `NewTaskUseCase` signature mismatch, `StatusAssigned` constant not exported.

- [ ] **Step 3: Implement usecase**

Replace `services/task-service/usecase/task.go` with:

```go
package usecase

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const (
	SubjectTaskCreated   = "task.created"
	SubjectOfferDeclined = "offer.declined"
	SubjectTaskFailed    = "task.failed"

	StatusOpen     = "open"
	StatusAssigned = "assigned"
	StatusFailed   = "failed"

	MaxReassignments = int32(3)
)

var (
	ErrWrongWorker  = errors.New("worker_id does not match assigned worker")
	ErrTerminalTask = errors.New("task is in terminal state")
)

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List() ([]*domain.Task, error)
	UpdateTask(task *domain.Task) error
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (alreadyDeclined bool, err error)
	PollEvents(limit int) ([]*domain.OutboxEvent, error)
	MarkPublished(ids []string) error
}

type TaskUseCase struct {
	repo TaskRepository
}

func NewTaskUseCase(repo TaskRepository) *TaskUseCase {
	return &TaskUseCase{repo: repo}
}

func (uc *TaskUseCase) CreateTask(description, clientID, city, cityID string) (*domain.Task, error) {
	if cityID == "" {
		return nil, fmt.Errorf("city_id is required: %w", domain.ErrInvalidInput)
	}
	id := uc.repo.NextID()
	task := &domain.Task{
		ID:          id,
		Description: description,
		ClientID:    clientID,
		City:        city,
		CityID:      cityID,
		Status:      StatusOpen,
	}
	payload, err := json.Marshal(map[string]string{
		"task_id":     id,
		"description": description,
		"client_id":   clientID,
		"city":        city,
		"city_id":     cityID,
	})
	if err != nil {
		return nil, err
	}
	if err := uc.repo.CreateWithEvent(task, SubjectTaskCreated, payload); err != nil {
		return nil, err
	}
	return task, nil
}

func (uc *TaskUseCase) GetTask(id string) (*domain.Task, error) {
	return uc.repo.GetByID(id)
}

func (uc *TaskUseCase) ListTasks() ([]*domain.Task, error) {
	return uc.repo.List()
}

// DeclineOffer declines the current offer on the task. Returns (ok, err).
// ok=true means the decline was accepted or was already processed (idempotent).
func (uc *TaskUseCase) DeclineOffer(taskID, workerID, reason string) (bool, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return false, err
	}
	if task.Status == StatusFailed {
		return false, ErrTerminalTask
	}
	if task.AssignedWorkerID != workerID {
		return false, ErrWrongWorker
	}

	task.ReassignmentCount++

	if task.ReassignmentCount >= MaxReassignments {
		task.Status = StatusFailed
		payload, _ := json.Marshal(map[string]interface{}{
			"task_id":   taskID,
			"client_id": task.ClientID,
			"reason":    "max_reassignments_reached",
		})
		if err := uc.repo.UpdateWithEvent(task, SubjectTaskFailed, payload); err != nil {
			return false, err
		}
		return true, nil
	}

	task.Status = StatusOpen
	task.AssignedWorkerID = ""
	payload, _ := json.Marshal(map[string]interface{}{
		"task_id":      taskID,
		"client_id":    task.ClientID,
		"task_city_id": task.CityID,
		"attempt":      task.ReassignmentCount,
	})
	alreadyDeclined, err := uc.repo.DeclineAndPublish(taskID, workerID, task, SubjectOfferDeclined, payload)
	if err != nil {
		return false, err
	}
	return !alreadyDeclined || true, nil
}

// HandleMatchFound processes a match.found event: assigns the task to the worker.
// Idempotent: if already assigned to the same worker, no-op.
func (uc *TaskUseCase) HandleMatchFound(taskID, workerID string) error {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return err
	}
	if task.AssignedWorkerID == workerID {
		return nil
	}
	task.Status = StatusAssigned
	task.AssignedWorkerID = workerID
	return uc.repo.UpdateTask(task)
}

// HandleMatchExhausted processes a match.exhausted event: marks the task as failed.
func (uc *TaskUseCase) HandleMatchExhausted(taskID string) error {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return err
	}
	if task.Status == StatusFailed {
		return nil
	}
	task.Status = StatusFailed
	payload, _ := json.Marshal(map[string]interface{}{
		"task_id":   taskID,
		"client_id": task.ClientID,
		"reason":    "snapshot_exhausted",
	})
	return uc.repo.UpdateWithEvent(task, SubjectTaskFailed, payload)
}
```

Also add `ErrInvalidInput` to `services/task-service/domain/models.go`:

```go
var ErrInvalidInput = errors.New("invalid input")
```

- [ ] **Step 4: Run tests — GREEN**

```bash
go test ./services/task-service/usecase/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add services/task-service/usecase/ services/task-service/domain/models.go
git commit -m "feat(task-service): implement DeclineOffer and HandleMatchExhausted usecases"
```

---

## Task 5: task-service infra/subscriber.go — match.found + match.exhausted

**Files:**
- Create: `services/task-service/infra/subscriber.go`
- Modify: `services/task-service/infra/subscriber_test.go`

- [ ] **Step 1: Write failing test**

Replace content of `services/task-service/infra/subscriber_test.go`:

```go
package infra_test

import (
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/infra"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

type fakeTaskHandler struct {
	matchFoundCalls    []matchFoundCall
	exhaustedCalls     []string
}

type matchFoundCall struct{ taskID, workerID string }

func (f *fakeTaskHandler) HandleMatchFound(taskID, workerID string) error {
	f.matchFoundCalls = append(f.matchFoundCalls, matchFoundCall{taskID, workerID})
	return nil
}
func (f *fakeTaskHandler) HandleMatchExhausted(taskID string) error {
	f.exhaustedCalls = append(f.exhaustedCalls, taskID)
	return nil
}

func TestEC004_DuplicateMatchFoundIdempotent(t *testing.T) {
	handler := &fakeTaskHandler{}
	sub := infra.NewTaskEventSubscriber(handler)

	payload, _ := json.Marshal(map[string]string{
		"task_id":   "t1",
		"worker_id": "w1",
	})
	// Deliver the same event twice
	if err := sub.HandleMatchFound(payload); err != nil {
		t.Fatalf("first delivery error: %v", err)
	}
	if err := sub.HandleMatchFound(payload); err != nil {
		t.Fatalf("second delivery error: %v", err)
	}
	if len(handler.matchFoundCalls) != 2 {
		t.Errorf("expected 2 calls to usecase (idempotency is usecase's job), got %d", len(handler.matchFoundCalls))
	}
}

func TestMatchExhaustedRouting(t *testing.T) {
	handler := &fakeTaskHandler{}
	sub := infra.NewTaskEventSubscriber(handler)

	payload, _ := json.Marshal(map[string]string{"task_id": "t1"})
	if err := sub.HandleMatchExhausted(payload); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(handler.exhaustedCalls) != 1 || handler.exhaustedCalls[0] != "t1" {
		t.Errorf("expected exhausted call with t1, got %v", handler.exhaustedCalls)
	}
}

// Ensure domain and usecase packages compile in this test package
var _ = domain.Task{}
var _ = usecase.StatusOpen
```

- [ ] **Step 2: Run — RED**

```bash
go test ./services/task-service/infra/...
```

Expected: FAIL — `infra.NewTaskEventSubscriber` does not exist.

- [ ] **Step 3: Create subscriber.go**

Create `services/task-service/infra/subscriber.go`:

```go
package infra

import (
	"encoding/json"
	"fmt"
)

type MatchEventHandler interface {
	HandleMatchFound(taskID, workerID string) error
	HandleMatchExhausted(taskID string) error
}

type TaskEventSubscriber struct {
	handler MatchEventHandler
}

func NewTaskEventSubscriber(handler MatchEventHandler) *TaskEventSubscriber {
	return &TaskEventSubscriber{handler: handler}
}

func (s *TaskEventSubscriber) HandleMatchFound(payload []byte) error {
	var ev struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("match.found: unmarshal: %w", err)
	}
	return s.handler.HandleMatchFound(ev.TaskID, ev.WorkerID)
}

func (s *TaskEventSubscriber) HandleMatchExhausted(payload []byte) error {
	var ev struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("match.exhausted: unmarshal: %w", err)
	}
	return s.handler.HandleMatchExhausted(ev.TaskID)
}
```

- [ ] **Step 4: Run — GREEN**

```bash
go test ./services/task-service/infra/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add services/task-service/infra/
git commit -m "feat(task-service): add NATS subscriber for match.found and match.exhausted"
```

---

## Task 6: task-service handler — DeclineOffer gRPC

**Files:**
- Modify: `services/task-service/handler/grpc.go`
- Modify: `services/task-service/main.go`

- [ ] **Step 1: Extend TaskUseCase interface in handler and add DeclineOffer handler**

In `services/task-service/handler/grpc.go`, update the `TaskUseCase` interface and add the handler:

```go
type TaskUseCase interface {
	CreateTask(description, clientID, city, cityID string) (*domain.Task, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks() ([]*domain.Task, error)
	DeclineOffer(taskID, workerID, reason string) (bool, error)
	HandleMatchFound(taskID, workerID string) error
	HandleMatchExhausted(taskID string) error
}
```

Add to the handler struct's methods:

```go
func (h *TaskGRPCHandler) DeclineOffer(ctx context.Context, req *taskv1.DeclineOfferRequest) (*taskv1.DeclineOfferResponse, error) {
	if req.TaskId == "" || req.WorkerId == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and worker_id are required")
	}
	ok, err := h.uc.DeclineOffer(req.TaskId, req.WorkerId, req.Reason)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil, status.Error(codes.NotFound, err.Error())
		case errors.Is(err, ucpkg.ErrWrongWorker):
			return nil, status.Error(codes.PermissionDenied, err.Error())
		case errors.Is(err, ucpkg.ErrTerminalTask):
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}
	return &taskv1.DeclineOfferResponse{Ok: ok}, nil
}
```

Also update `domainToProto` to map `CityID`:

```go
func domainToProto(t *domain.Task) *taskv1.Task {
	return &taskv1.Task{
		Id:                t.ID,
		Description:       t.Description,
		ClientId:          t.ClientID,
		City:              t.City,
		CityId:            t.CityID,
		Status:            t.Status,
		AssignedWorkerId:  t.AssignedWorkerID,
		ReassignmentCount: t.ReassignmentCount,
	}
}
```

- [ ] **Step 2: Wire subscriber in main.go**

In `services/task-service/main.go`, after wiring the usecase, add NATS subscriptions:

```go
subscriber := infra.NewTaskEventSubscriber(uc)

nc.Subscribe("match.found", func(msg *nats.Msg) {
	if err := subscriber.HandleMatchFound(msg.Data); err != nil {
		log.Printf("match.found handler error: %v", err)
	}
})
nc.Subscribe("match.exhausted", func(msg *nats.Msg) {
	if err := subscriber.HandleMatchExhausted(msg.Data); err != nil {
		log.Printf("match.exhausted handler error: %v", err)
	}
})
```

Also update `CreateTask` call in handler to pass `cityID` from `req.CityId`.

- [ ] **Step 3: Build**

```bash
go build ./services/task-service/...
```

Expected: OK.

- [ ] **Step 4: Run tests**

```bash
go test ./services/task-service/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add services/task-service/handler/ services/task-service/main.go
git commit -m "feat(task-service): wire DeclineOffer gRPC handler and NATS subscribers"
```

---

## Task 7: matching-service domain — WorkerInfo.CityID, MatchResult fields

**Files:**
- Modify: `services/matching-service/domain/models.go`

- [ ] **Step 1: Update domain models**

```go
type WorkerInfo struct {
	ID     string
	Name   string
	Skills []string
	CityID string
}

type MatchResult struct {
	MatchID    string
	TaskID     string
	ClientID   string
	TaskCityID string
	Candidates []MatchCandidate
	Status     string
}

type MatchFoundEvent struct {
	TaskID   string
	WorkerID string
	WorkerName string
	ClientID string
	Attempt  int32
}
```

- [ ] **Step 2: Build**

```bash
go build ./services/matching-service/...
```

Expected: compile errors in gateway and usecase — callers don't pass CityID/ClientID yet. Fix will come in Tasks 9-11.

- [ ] **Step 3: Commit domain only**

```bash
git add services/matching-service/domain/models.go
git commit -m "feat(matching-service): add CityID to WorkerInfo, ClientID/TaskCityID to MatchResult"
```

---

## Task 8: matching-service repository — GetCandidatesByTaskID, CreateAttemptPendingIfAbsent

**Files:**
- Modify: `services/matching-service/repository/memory.go`
- Modify: `services/matching-service/usecase/matching.go` (interface only)

- [ ] **Step 1: Extend MatchRepository interface**

In `services/matching-service/usecase/matching.go`, update the `MatchRepository` interface:

```go
type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CreateAttemptPendingIfAbsent(taskID string, attempt int32) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool
	GetByID(matchID string) (*domain.MatchResult, error)
	GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error)
}
```

- [ ] **Step 2: Implement new methods in memory repo**

In `services/matching-service/repository/memory.go`:

```go
type MemoryMatchRepository struct {
	mu      sync.Mutex
	matches map[string]*domain.MatchResult // by matchID
	taskMatches map[string]string           // taskID → matchID (for CreatePendingIfAbsent)
	attemptMatches map[string]string        // "taskID:attempt" → matchID
	outbox  []*domain.OutboxEvent
	seq     int
	evtSeq  int
}

func NewMemoryMatchRepository() *MemoryMatchRepository {
	return &MemoryMatchRepository{
		matches:        make(map[string]*domain.MatchResult),
		taskMatches:    make(map[string]string),
		attemptMatches: make(map[string]string),
	}
}

const attemptKeyFmt = "%s:%d"

func (r *MemoryMatchRepository) CreateAttemptPendingIfAbsent(taskID string, attempt int32) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := fmt.Sprintf(attemptKeyFmt, taskID, attempt)
	if existing, ok := r.attemptMatches[key]; ok {
		m := r.matches[existing]
		return existing, m.Status == "completed"
	}
	r.seq++
	matchID := fmt.Sprintf("match-%d", r.seq)
	r.matches[matchID] = &domain.MatchResult{
		MatchID: matchID,
		TaskID:  taskID,
		Status:  "pending",
	}
	r.attemptMatches[key] = matchID
	return matchID, false
}

func (r *MemoryMatchRepository) GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.matches {
		if m.TaskID == taskID && m.Status == "completed" && len(m.Candidates) > 0 {
			return m.Candidates, nil
		}
	}
	return nil, nil
}
```

Also update `CompleteWithEvent` to accept `clientID` and `taskCityID`:

```go
func (r *MemoryMatchRepository) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.matches[matchID]
	if !ok || m.Status == "completed" {
		return false
	}
	m.Status = "completed"
	m.Candidates = candidates
	m.ClientID = clientID
	m.TaskCityID = taskCityID
	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return true
}
```

- [ ] **Step 3: Build**

```bash
go build ./services/matching-service/...
```

Expected: compile errors where `CompleteWithEvent` is called without new args. Fix in Task 10.

- [ ] **Step 4: Commit**

```bash
git add services/matching-service/repository/ services/matching-service/usecase/matching.go
git commit -m "feat(matching-service): add CreateAttemptPendingIfAbsent and GetCandidatesByTaskID"
```

---

## Task 9: matching-service gateway/geo_service.go

**Files:**
- Create: `services/matching-service/gateway/geo_service.go`

- [ ] **Step 1: Create GeoDistanceProvider**

Create `services/matching-service/gateway/geo_service.go`:

```go
package gateway

import (
	"context"
	"fmt"
	"time"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const geoTimeout = 3 * time.Second

type GeoServiceGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoServiceGateway(addr string) (*GeoServiceGateway, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("geo-service dial %s: %w", addr, err)
	}
	return &GeoServiceGateway{client: geov1.NewGeoServiceClient(conn)}, nil
}

// GetDistances returns distances from taskCityID to each worker city, in the same order as workerCityIDs.
// Returns (nil, nil) on timeout or unavailability — caller must handle degraded mode.
func (g *GeoServiceGateway) GetDistances(ctx context.Context, taskCityID string, workerCityIDs []string) ([]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, geoTimeout)
	defer cancel()

	pairs := make([]*geov1.DistancePair, len(workerCityIDs))
	for i, wCityID := range workerCityIDs {
		pairs[i] = &geov1.DistancePair{CityFrom: taskCityID, CityTo: wCityID}
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: pairs})
	if err != nil {
		return nil, nil // degraded: caller falls back to worker_id sort
	}
	return resp.Distances, nil
}
```

- [ ] **Step 2: Build**

```bash
go build ./services/matching-service/...
```

Expected: OK.

- [ ] **Step 3: Commit**

```bash
git add services/matching-service/gateway/geo_service.go
git commit -m "feat(matching-service): implement GeoServiceGateway for distance-based tie-breaking"
```

---

## Task 10: matching-service usecase — ProcessTaskCreated, ProcessOfferDeclined, geo tie-breaking

**Files:**
- Modify: `services/matching-service/usecase/matching.go`
- Modify: `services/matching-service/gateway/worker_facade.go`
- Modify: `services/matching-service/usecase/matching_geo_test.go`
- Modify: `services/matching-service/usecase/matching_reassign_test.go`

- [ ] **Step 1: Fix worker_facade.go to map CityID**

In `services/matching-service/gateway/worker_facade.go`, update the `WorkerInfo` mapping:

```go
workers = append(workers, domain.WorkerInfo{
	ID:     w.Id,
	Name:   w.Name,
	Skills: w.Skills,
	CityID: w.CityId,
})
```

- [ ] **Step 2: Write failing tests**

Replace content of `services/matching-service/usecase/matching_geo_test.go`:

```go
package usecase_test

import (
	"context"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

type fakeGeo struct {
	distances []float64
	err       error
}

func (f *fakeGeo) GetDistances(ctx context.Context, taskCityID string, workerCityIDs []string) ([]float64, error) {
	return f.distances, f.err
}

func TestEC005_WorkerMissingCityID(t *testing.T) {
	// Worker with empty CityID should sort last (degraded position).
	workers := []domain.WorkerInfo{
		{ID: "w1", Skills: []string{"go"}, CityID: ""},
		{ID: "w2", Skills: []string{"go"}, CityID: "city-1"},
	}
	geo := &fakeGeo{distances: []float64{0, 100}}
	sorted := usecase.SortCandidatesByGeo("city-1", workers, geo.distances)
	if len(sorted) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(sorted))
	}
	// w2 has distance 100 (finite), w1 has no city (treated as MaxFloat64) → w2 first
	if sorted[0].WorkerID != "w2" {
		t.Errorf("expected w2 first, got %s", sorted[0].WorkerID)
	}
}
```

Replace content of `services/matching-service/usecase/matching_reassign_test.go`:

```go
package usecase_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

// fakeMatchRepo is a test double for MatchRepository.
type fakeMatchRepo struct {
	matches        map[string]*domain.MatchResult
	taskMatches    map[string]string
	attemptMatches map[string]string
	events         []fakeMatchEvent
	seq            int
}

type fakeMatchEvent struct{ subject string; payload []byte }

func newFakeMatchRepo() *fakeMatchRepo {
	return &fakeMatchRepo{
		matches:        make(map[string]*domain.MatchResult),
		taskMatches:    make(map[string]string),
		attemptMatches: make(map[string]string),
	}
}

func (r *fakeMatchRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	if id, ok := r.taskMatches[taskID]; ok {
		return id, r.matches[id].Status == "completed"
	}
	r.seq++
	id := fmt.Sprintf("match-%d", r.seq)
	r.matches[id] = &domain.MatchResult{MatchID: id, TaskID: taskID, Status: "pending"}
	r.taskMatches[taskID] = id
	return id, false
}

func (r *fakeMatchRepo) CreateAttemptPendingIfAbsent(taskID string, attempt int32) (string, bool) {
	key := fmt.Sprintf("%s:%d", taskID, attempt)
	if id, ok := r.attemptMatches[key]; ok {
		return id, r.matches[id].Status == "completed"
	}
	r.seq++
	id := fmt.Sprintf("match-%d", r.seq)
	r.matches[id] = &domain.MatchResult{MatchID: id, TaskID: taskID, Status: "pending"}
	r.attemptMatches[key] = id
	return id, false
}

func (r *fakeMatchRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool {
	m, ok := r.matches[matchID]
	if !ok || m.Status == "completed" {
		return false
	}
	m.Status = "completed"
	m.Candidates = candidates
	r.events = append(r.events, fakeMatchEvent{subject, payload})
	return true
}

func (r *fakeMatchRepo) GetByID(id string) (*domain.MatchResult, error) {
	m, ok := r.matches[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return m, nil
}

func (r *fakeMatchRepo) GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error) {
	for _, m := range r.matches {
		if m.TaskID == taskID && m.Status == "completed" {
			return m.Candidates, nil
		}
	}
	return nil, nil
}

type fakeWorkerGateway struct {
	workers []domain.WorkerInfo
}

func (f *fakeWorkerGateway) SearchBySkills(description string) ([]domain.WorkerInfo, error) {
	return f.workers, nil
}

type fakeSkillAnalyzer struct{}
func (f *fakeSkillAnalyzer) ExtractSkills(description string) []string { return []string{"go"} }

type fakeReviewGateway struct{}
func (f *fakeReviewGateway) GetRatings(workerIDs []string) (map[string]float64, error) {
	m := make(map[string]float64)
	for _, id := range workerIDs {
		m[id] = 4.5
	}
	return m, nil
}

type fakeGeoProvider struct{ distances []float64 }
func (f *fakeGeoProvider) GetDistances(ctx interface{}, taskCityID string, workerCityIDs []string) ([]float64, error) {
	return f.distances, nil
}

import "fmt"

func TestEC001_ZeroInitialCandidates(t *testing.T) {
	repo := newFakeMatchRepo()
	wg := &fakeWorkerGateway{workers: nil}
	uc := usecase.NewMatchingUseCase(repo, wg, &fakeSkillAnalyzer{}, &fakeReviewGateway{}, nil)

	err := uc.ProcessTaskCreated("t1", "fix go service", "Moscow", "city-1", "client-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// expect match.exhausted published
	if len(repo.events) == 0 || repo.events[0].subject != "match.exhausted" {
		t.Error("expected match.exhausted event when zero candidates")
	}
}

func TestEC007_SnapshotExhausted(t *testing.T) {
	repo := newFakeMatchRepo()
	// Pre-seed a snapshot with one candidate already used at attempt=0
	candidates := []domain.MatchCandidate{{WorkerID: "w1", WorkerName: "Alice"}}
	id, _ := repo.CreatePendingIfAbsent("t1")
	repo.CompleteWithEvent(id, candidates, []byte("{}"), "match.found", "c1", "city-1")

	wg := &fakeWorkerGateway{workers: []domain.WorkerInfo{{ID: "w1", Name: "Alice", Skills: []string{"go"}}}}
	uc := usecase.NewMatchingUseCase(repo, wg, &fakeSkillAnalyzer{}, &fakeReviewGateway{}, nil)

	// Decline at attempt=1 with exhausted snapshot (only 1 candidate, attempt=1 >= len)
	err := uc.ProcessOfferDeclined("t1", "client-1", "city-1", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// expect match.exhausted
	evts := repo.events
	if len(evts) == 0 || evts[len(evts)-1].subject != "match.exhausted" {
		t.Error("expected match.exhausted when snapshot exhausted")
	}
}

func TestEC008_DuplicateOfferDeclined(t *testing.T) {
	repo := newFakeMatchRepo()
	wg := &fakeWorkerGateway{workers: []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", Skills: []string{"go"}},
		{ID: "w2", Name: "Bob", Skills: []string{"go"}},
	}}
	uc := usecase.NewMatchingUseCase(repo, wg, &fakeSkillAnalyzer{}, &fakeReviewGateway{}, nil)

	// First task.created — snapshot built
	uc.ProcessTaskCreated("t1", "fix go", "Moscow", "city-1", "c1")
	evtsBefore := len(repo.events)

	// First offer.declined at attempt=1
	uc.ProcessOfferDeclined("t1", "c1", "city-1", 1)
	evtsAfter := len(repo.events)

	// Duplicate offer.declined at attempt=1 — dedup key "t1:1" already completed
	uc.ProcessOfferDeclined("t1", "c1", "city-1", 1)
	if len(repo.events) != evtsAfter {
		t.Error("duplicate offer.declined must not emit additional events")
	}
	_ = evtsBefore
}

func TestEC009_EmptySnapshot(t *testing.T) {
	repo := newFakeMatchRepo()
	wg := &fakeWorkerGateway{workers: nil}
	uc := usecase.NewMatchingUseCase(repo, wg, &fakeSkillAnalyzer{}, &fakeReviewGateway{}, nil)

	uc.ProcessTaskCreated("t1", "fix go", "Moscow", "city-1", "c1")
	if len(repo.events) == 0 || repo.events[0].subject != "match.exhausted" {
		t.Error("expected match.exhausted for empty snapshot")
	}
}
```

- [ ] **Step 3: Run — RED**

```bash
go test ./services/matching-service/usecase/...
```

Expected: FAIL.

- [ ] **Step 4: Implement ProcessTaskCreated + ProcessOfferDeclined + SortCandidatesByGeo**

Replace `services/matching-service/usecase/matching.go`:

```go
package usecase

import (
	"context"
	"encoding/json"
	"math"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CreateAttemptPendingIfAbsent(taskID string, attempt int32) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool
	GetByID(matchID string) (*domain.MatchResult, error)
	GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error)
}

type WorkerGateway interface {
	SearchBySkills(description string) ([]domain.WorkerInfo, error)
}

type SkillAnalyzer interface {
	ExtractSkills(description string) []string
}

type ReviewGateway interface {
	GetRatings(workerIDs []string) (map[string]float64, error)
}

type GeoDistanceProvider interface {
	GetDistances(ctx context.Context, taskCityID string, workerCityIDs []string) ([]float64, error)
}

const (
	SubjectMatchFound    = "match.found"
	SubjectMatchExhausted = "match.exhausted"
)

type MatchingUseCase struct {
	repo     MatchRepository
	workers  WorkerGateway
	skills   SkillAnalyzer
	reviews  ReviewGateway
	geo      GeoDistanceProvider // may be nil — degraded mode
}

func NewMatchingUseCase(repo MatchRepository, workers WorkerGateway, skills SkillAnalyzer, reviews ReviewGateway, geo GeoDistanceProvider) *MatchingUseCase {
	return &MatchingUseCase{repo: repo, workers: workers, skills: skills, reviews: reviews, geo: geo}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, cityID, clientID string) error {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if alreadyCompleted {
		return nil
	}
	candidates, err := uc.buildCandidates(description, cityID)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		payload, _ := json.Marshal(map[string]string{"task_id": taskID, "client_id": clientID})
		uc.repo.CompleteWithEvent(matchID, nil, payload, SubjectMatchExhausted, clientID, cityID)
		return nil
	}
	payload := buildMatchFoundPayload(taskID, clientID, candidates[0], 0)
	uc.repo.CompleteWithEvent(matchID, candidates, payload, SubjectMatchFound, clientID, cityID)
	return nil
}

func (uc *MatchingUseCase) ProcessOfferDeclined(taskID, clientID, taskCityID string, attempt int32) error {
	matchID, alreadyCompleted := uc.repo.CreateAttemptPendingIfAbsent(taskID, attempt)
	if alreadyCompleted {
		return nil
	}
	snapshot, err := uc.repo.GetCandidatesByTaskID(taskID)
	if err != nil {
		return err
	}
	if int(attempt) >= len(snapshot) {
		payload, _ := json.Marshal(map[string]string{"task_id": taskID, "client_id": clientID})
		uc.repo.CompleteWithEvent(matchID, snapshot, payload, SubjectMatchExhausted, clientID, taskCityID)
		return nil
	}
	next := snapshot[attempt]
	payload := buildMatchFoundPayload(taskID, clientID, next, attempt)
	uc.repo.CompleteWithEvent(matchID, snapshot, payload, SubjectMatchFound, clientID, taskCityID)
	return nil
}

func (uc *MatchingUseCase) buildCandidates(description, taskCityID string) ([]domain.MatchCandidate, error) {
	workers, err := uc.workers.SearchBySkills(description)
	if err != nil {
		return nil, err
	}
	if len(workers) == 0 {
		return nil, nil
	}
	ids := make([]string, len(workers))
	for i, w := range workers {
		ids[i] = w.ID
	}
	ratings, err := uc.reviews.GetRatings(ids)
	if err != nil {
		ratings = map[string]float64{}
	}

	type ranked struct {
		w      domain.WorkerInfo
		rating float64
	}
	rankedWorkers := make([]ranked, len(workers))
	for i, w := range workers {
		rankedWorkers[i] = ranked{w: w, rating: ratings[w.ID]}
	}
	sort.SliceStable(rankedWorkers, func(i, j int) bool {
		return rankedWorkers[i].rating > rankedWorkers[j].rating
	})

	// Geo tie-breaking within equal-rating groups.
	var distances []float64
	if uc.geo != nil && taskCityID != "" {
		cityIDs := make([]string, len(rankedWorkers))
		for i, r := range rankedWorkers {
			cityIDs[i] = r.w.CityID
		}
		distances, _ = uc.geo.GetDistances(context.Background(), taskCityID, cityIDs)
	}

	candidates := make([]domain.MatchCandidate, len(rankedWorkers))
	for i, r := range rankedWorkers {
		candidates[i] = domain.MatchCandidate{WorkerID: r.w.ID, WorkerName: r.w.Name}
	}
	if len(distances) == len(candidates) {
		candidates = SortCandidatesByGeo(taskCityID, workersFromRanked(rankedWorkers), distances)
	}
	return candidates, nil
}

func workersFromRanked(rs []struct {
	w      domain.WorkerInfo
	rating float64
}) []domain.WorkerInfo {
	out := make([]domain.WorkerInfo, len(rs))
	for i, r := range rs {
		out[i] = r.w
	}
	return out
}

// SortCandidatesByGeo sorts workers by distance; workers with empty CityID go last.
// distances must be in the same order as workers.
func SortCandidatesByGeo(taskCityID string, workers []domain.WorkerInfo, distances []float64) []domain.MatchCandidate {
	type entry struct {
		worker   domain.WorkerInfo
		distance float64
	}
	entries := make([]entry, len(workers))
	for i, w := range workers {
		d := math.MaxFloat64
		if w.CityID != "" && i < len(distances) {
			d = distances[i]
		}
		entries[i] = entry{w, d}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].distance != entries[j].distance {
			return entries[i].distance < entries[j].distance
		}
		return entries[i].worker.ID < entries[j].worker.ID
	})
	out := make([]domain.MatchCandidate, len(entries))
	for i, e := range entries {
		out[i] = domain.MatchCandidate{WorkerID: e.worker.ID, WorkerName: e.worker.Name}
	}
	return out
}

func buildMatchFoundPayload(taskID, clientID string, candidate domain.MatchCandidate, attempt int32) []byte {
	b, _ := json.Marshal(map[string]interface{}{
		"task_id":     taskID,
		"worker_id":   candidate.WorkerID,
		"worker_name": candidate.WorkerName,
		"client_id":   clientID,
		"attempt":     attempt,
	})
	return b
}
```

Note: the `workersFromRanked` helper uses an anonymous struct literal from the closure — adjust to use a named struct for clarity:

```go
type rankedWorker struct {
	w      domain.WorkerInfo
	rating float64
}
```

Use `[]rankedWorker` throughout and remove the anonymous-struct `workersFromRanked`.

- [ ] **Step 5: Run — GREEN**

```bash
go test ./services/matching-service/usecase/...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add services/matching-service/usecase/ services/matching-service/gateway/worker_facade.go
git commit -m "feat(matching-service): implement ProcessTaskCreated, ProcessOfferDeclined, geo tie-breaking"
```

---

## Task 11: matching-service infra/subscriber.go — offer.declined subscriber + main.go wiring

**Files:**
- Modify: `services/matching-service/infra/subscriber.go`
- Modify: `services/matching-service/main.go`

- [ ] **Step 1: Extend subscriber to handle offer.declined**

In `services/matching-service/infra/subscriber.go`, update the `TaskCreatedHandler` interface and add `OfferDeclinedHandler`:

```go
type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, city, cityID, clientID string) error
}

type OfferDeclinedHandler interface {
	ProcessOfferDeclined(taskID, clientID, taskCityID string, attempt int32) error
}

type MatchingSubscriber struct {
	taskCreated   TaskCreatedHandler
	offerDeclined OfferDeclinedHandler
}

func NewMatchingSubscriber(tc TaskCreatedHandler, od OfferDeclinedHandler) *MatchingSubscriber {
	return &MatchingSubscriber{taskCreated: tc, offerDeclined: od}
}
```

Update `ProcessTaskCreated` handler to unmarshal `city_id` and `client_id`:

```go
func (s *MatchingSubscriber) HandleTaskCreated(payload []byte) error {
	var ev struct {
		TaskID      string `json:"task_id"`
		Description string `json:"description"`
		ClientID    string `json:"client_id"`
		City        string `json:"city"`
		CityID      string `json:"city_id"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("task.created unmarshal: %w", err)
	}
	return s.taskCreated.ProcessTaskCreated(ev.TaskID, ev.Description, ev.City, ev.CityID, ev.ClientID)
}

func (s *MatchingSubscriber) HandleOfferDeclined(payload []byte) error {
	var ev struct {
		TaskID     string `json:"task_id"`
		ClientID   string `json:"client_id"`
		TaskCityID string `json:"task_city_id"`
		Attempt    int32  `json:"attempt"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("offer.declined unmarshal: %w", err)
	}
	return s.offerDeclined.ProcessOfferDeclined(ev.TaskID, ev.ClientID, ev.TaskCityID, ev.Attempt)
}
```

- [ ] **Step 2: Wire geo-service in main.go**

In `services/matching-service/main.go`:

```go
const defaultGeoServiceAddr = "localhost:50060"

// In main():
geoAddr := os.Getenv("GEO_SERVICE_ADDR")
if geoAddr == "" {
	geoAddr = defaultGeoServiceAddr
}
geoGateway, err := gateway.NewGeoServiceGateway(geoAddr)
if err != nil {
	log.Fatalf("geo-service connect: %v", err)
}

uc := usecase.NewMatchingUseCase(repo, workerGateway, skillAnalyzer, reviewGateway, geoGateway)
sub := infra.NewMatchingSubscriber(uc, uc)

nc.Subscribe("task.created", func(msg *nats.Msg) {
	if err := sub.HandleTaskCreated(msg.Data); err != nil {
		log.Printf("task.created error: %v", err)
	}
})
nc.Subscribe("offer.declined", func(msg *nats.Msg) {
	if err := sub.HandleOfferDeclined(msg.Data); err != nil {
		log.Printf("offer.declined error: %v", err)
	}
})
```

- [ ] **Step 3: Build and test**

```bash
go build ./services/matching-service/...
go test ./services/matching-service/...
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add services/matching-service/infra/ services/matching-service/main.go
git commit -m "feat(matching-service): add offer.declined subscriber and wire geo-service"
```

---

## Task 12: notification-service domain — MatchFoundEvent fields

**Files:**
- Modify: `services/notification-service/domain/models.go`

- [ ] **Step 1: Update domain**

```go
type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
	ClientID   string
	Attempt    int32
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
```

- [ ] **Step 2: Build**

```bash
go build ./services/notification-service/...
```

- [ ] **Step 3: Commit**

```bash
git add services/notification-service/domain/models.go
git commit -m "feat(notification-service): add ClientID/Attempt to MatchFoundEvent, add TaskFailedEvent"
```

---

## Task 13: notification-service repository — failedTasks map, MarkTaskFailed

**Files:**
- Modify: `services/notification-service/repository/memory.go`
- Modify: `services/notification-service/usecase/notification.go` (interface only)

- [ ] **Step 1: Update NotificationRepository interface**

In `services/notification-service/usecase/notification.go`, add to the `NotificationRepository` interface:

```go
type NotificationRepository interface {
	IsProcessed(key string) bool
	MarkProcessed(key string)
	IsTaskFailed(taskID string) bool
	MarkTaskFailed(taskID string)
}
```

- [ ] **Step 2: Implement in memory repo**

In `services/notification-service/repository/memory.go`:

```go
type MemoryNotificationRepository struct {
	mu          sync.Mutex
	processed   map[string]bool
	failedTasks map[string]bool
}

func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{
		processed:   make(map[string]bool),
		failedTasks: make(map[string]bool),
	}
}

func (r *MemoryNotificationRepository) IsTaskFailed(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failedTasks[taskID]
}

func (r *MemoryNotificationRepository) MarkTaskFailed(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failedTasks[taskID] = true
}
```

- [ ] **Step 3: Build**

```bash
go build ./services/notification-service/...
```

- [ ] **Step 4: Commit**

```bash
git add services/notification-service/repository/ services/notification-service/usecase/notification.go
git commit -m "feat(notification-service): add failedTasks dedup to repository"
```

---

## Task 14: notification-service usecase — remove TaskID fallback, HandleTaskFailed

**Files:**
- Modify: `services/notification-service/usecase/notification.go`
- Modify: `services/notification-service/usecase/notification_reassign_test.go`

- [ ] **Step 1: Write failing tests**

Replace content of `services/notification-service/usecase/notification_reassign_test.go`:

```go
package usecase_test

import (
	"sync"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/usecase"
)

type fakeNotifRepo struct {
	mu          sync.Mutex
	processed   map[string]bool
	failedTasks map[string]bool
}

func newFakeNotifRepo() *fakeNotifRepo {
	return &fakeNotifRepo{
		processed:   make(map[string]bool),
		failedTasks: make(map[string]bool),
	}
}

func (r *fakeNotifRepo) IsProcessed(key string) bool {
	r.mu.Lock(); defer r.mu.Unlock()
	return r.processed[key]
}
func (r *fakeNotifRepo) MarkProcessed(key string) {
	r.mu.Lock(); defer r.mu.Unlock()
	r.processed[key] = true
}
func (r *fakeNotifRepo) IsTaskFailed(taskID string) bool {
	r.mu.Lock(); defer r.mu.Unlock()
	return r.failedTasks[taskID]
}
func (r *fakeNotifRepo) MarkTaskFailed(taskID string) {
	r.mu.Lock(); defer r.mu.Unlock()
	r.failedTasks[taskID] = true
}

type fakeSender struct{ sent []string }
func (f *fakeSender) SendNotification(clientID, message string) error {
	f.sent = append(f.sent, clientID+":"+message)
	return nil
}

func TestEC010_MissingClientID(t *testing.T) {
	repo := newFakeNotifRepo()
	sender := &fakeSender{}
	uc := usecase.NewNotificationUseCase(repo, sender)

	ev := &domain.MatchFoundEvent{
		MatchID:    "m1",
		TaskID:     "t1",
		WorkerID:   "w1",
		WorkerName: "Alice",
		ClientID:   "", // missing
	}
	err := uc.HandleMatchFound(ev)
	if err == nil {
		t.Fatal("expected error for missing client_id")
	}
}

func TestEC014_NoTaskIDFallbackDedup(t *testing.T) {
	repo := newFakeNotifRepo()
	sender := &fakeSender{}
	uc := usecase.NewNotificationUseCase(repo, sender)

	ev1 := &domain.MatchFoundEvent{MatchID: "m1", TaskID: "t1", WorkerID: "w1", WorkerName: "Alice", ClientID: "c1"}
	ev2 := &domain.MatchFoundEvent{MatchID: "m2", TaskID: "t1", WorkerID: "w2", WorkerName: "Bob", ClientID: "c1"} // same task, different match

	uc.HandleMatchFound(ev1)
	uc.HandleMatchFound(ev2)

	// m1 and m2 are different MatchIDs — both should be processed (no TaskID dedup)
	if len(sender.sent) != 2 {
		t.Errorf("expected 2 notifications (MatchID-only dedup), got %d", len(sender.sent))
	}
}

func TestEC015_DuplicateTaskFailed(t *testing.T) {
	repo := newFakeNotifRepo()
	sender := &fakeSender{}
	uc := usecase.NewNotificationUseCase(repo, sender)

	ev := &domain.TaskFailedEvent{TaskID: "t1", ClientID: "c1", Reason: "max_reassignments_reached"}
	uc.HandleTaskFailed(ev)
	uc.HandleTaskFailed(ev) // duplicate

	if len(sender.sent) != 1 {
		t.Errorf("expected 1 notification for duplicate task.failed, got %d", len(sender.sent))
	}
}
```

- [ ] **Step 2: Run — RED**

```bash
go test ./services/notification-service/usecase/...
```

Expected: FAIL.

- [ ] **Step 3: Implement updated usecase**

Replace `services/notification-service/usecase/notification.go`:

```go
package usecase

import (
	"errors"
	"fmt"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

var ErrMissingClientID = errors.New("client_id is required for notification")

type NotificationRepository interface {
	IsProcessed(key string) bool
	MarkProcessed(key string)
	IsTaskFailed(taskID string) bool
	MarkTaskFailed(taskID string)
}

type NotificationSender interface {
	SendNotification(clientID, message string) error
}

type NotificationUseCase struct {
	repo   NotificationRepository
	sender NotificationSender
}

func NewNotificationUseCase(repo NotificationRepository, sender NotificationSender) *NotificationUseCase {
	return &NotificationUseCase{repo: repo, sender: sender}
}

func (uc *NotificationUseCase) HandleMatchFound(ev *domain.MatchFoundEvent) error {
	if ev.ClientID == "" {
		return ErrMissingClientID
	}
	if uc.repo.IsProcessed(ev.MatchID) {
		return nil
	}
	msg := fmt.Sprintf("Worker %s (%s) assigned to your task %s", ev.WorkerName, ev.WorkerID, ev.TaskID)
	if err := uc.sender.SendNotification(ev.ClientID, msg); err != nil {
		return err
	}
	uc.repo.MarkProcessed(ev.MatchID)
	return nil
}

func (uc *NotificationUseCase) HandleTaskFailed(ev *domain.TaskFailedEvent) error {
	if uc.repo.IsTaskFailed(ev.TaskID) {
		return nil
	}
	msg := fmt.Sprintf("Your task %s could not be assigned: %s", ev.TaskID, ev.Reason)
	if err := uc.sender.SendNotification(ev.ClientID, msg); err != nil {
		return err
	}
	uc.repo.MarkTaskFailed(ev.TaskID)
	return nil
}
```

- [ ] **Step 4: Run — GREEN**

```bash
go test ./services/notification-service/usecase/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add services/notification-service/usecase/
git commit -m "feat(notification-service): MatchID-only dedup, HandleTaskFailed, require client_id"
```

---

## Task 15: notification-service infra/subscriber.go — task.failed subscriber + main.go

**Files:**
- Modify: `services/notification-service/infra/subscriber.go`
- Modify: `services/notification-service/usecase/notification_reassign_test.go`
- Modify: `services/notification-service/main.go`

- [ ] **Step 1: Update subscriber**

In `services/notification-service/infra/subscriber.go`, add `TaskFailedHandler` and update `MatchFoundHandler` to include `client_id` and `attempt`:

```go
type MatchFoundHandler interface {
	HandleMatchFound(ev *domain.MatchFoundEvent) error
}

type TaskFailedHandler interface {
	HandleTaskFailed(ev *domain.TaskFailedEvent) error
}

type NotificationSubscriber struct {
	matchFound  MatchFoundHandler
	taskFailed  TaskFailedHandler
}

func NewNotificationSubscriber(mf MatchFoundHandler, tf TaskFailedHandler) *NotificationSubscriber {
	return &NotificationSubscriber{matchFound: mf, taskFailed: tf}
}

func (s *NotificationSubscriber) HandleMatchFound(payload []byte) error {
	var raw struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
		ClientID   string `json:"client_id"`
		Attempt    int32  `json:"attempt"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return fmt.Errorf("match.found unmarshal: %w", err)
	}
	ev := &domain.MatchFoundEvent{
		TaskID: raw.TaskID, WorkerID: raw.WorkerID, WorkerName: raw.WorkerName,
		MatchID: raw.MatchID, ClientID: raw.ClientID, Attempt: raw.Attempt,
	}
	return s.matchFound.HandleMatchFound(ev)
}

func (s *NotificationSubscriber) HandleTaskFailed(payload []byte) error {
	var raw struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return fmt.Errorf("task.failed unmarshal: %w", err)
	}
	ev := &domain.TaskFailedEvent{TaskID: raw.TaskID, ClientID: raw.ClientID, Reason: raw.Reason}
	return s.taskFailed.HandleTaskFailed(ev)
}
```

- [ ] **Step 2: Wire task.failed in main.go**

In `services/notification-service/main.go`:

```go
sub := infra.NewNotificationSubscriber(uc, uc)

nc.Subscribe("match.found", func(msg *nats.Msg) {
	if err := sub.HandleMatchFound(msg.Data); err != nil {
		log.Printf("match.found error: %v", err)
	}
})
nc.Subscribe("task.failed", func(msg *nats.Msg) {
	if err := sub.HandleTaskFailed(msg.Data); err != nil {
		log.Printf("task.failed error: %v", err)
	}
})
```

- [ ] **Step 3: Build and test**

```bash
go build ./services/notification-service/...
go test ./services/notification-service/...
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add services/notification-service/infra/ services/notification-service/main.go
git commit -m "feat(notification-service): add task.failed subscriber and main.go wiring"
```

---

## Task 16: api-gateway domain — DeclineOfferParams

**Files:**
- Modify: `services/api-gateway/domain/models.go`

- [ ] **Step 1: Add DeclineOfferParams**

```go
type DeclineOfferParams struct {
	TaskID   string
	WorkerID string
	Reason   string
}
```

- [ ] **Step 2: Build + commit**

```bash
go build ./services/api-gateway/...
git add services/api-gateway/domain/models.go
git commit -m "feat(api-gateway): add DeclineOfferParams domain model"
```

---

## Task 17: api-gateway gateway/task.go — DeclineOffer gateway call

**Files:**
- Modify: `services/api-gateway/gateway/task.go`

- [ ] **Step 1: Add DeclineOffer to TaskGateway**

Add to the interface and implementation:

```go
// In interface:
DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error

// In TaskGatewayImpl:
func (g *TaskGatewayImpl) DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error {
	req := &taskv1.DeclineOfferRequest{
		TaskId:   params.TaskID,
		WorkerId: params.WorkerID,
		Reason:   params.Reason,
	}
	_, err := g.client.DeclineOffer(ctx, req)
	return err
}
```

- [ ] **Step 2: Build + commit**

```bash
go build ./services/api-gateway/...
git add services/api-gateway/gateway/task.go
git commit -m "feat(api-gateway): add DeclineOffer to task gateway"
```

---

## Task 18: api-gateway usecase — DeclineOffer method

**Files:**
- Modify: `services/api-gateway/usecase/gateway.go`

- [ ] **Step 1: Add DeclineOffer to GatewayUseCase**

Add to the `TaskGateway` interface and `GatewayUseCase`:

```go
// In TaskGateway interface:
DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error

// Method:
func (uc *GatewayUseCase) DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error {
	return uc.tasks.DeclineOffer(ctx, params)
}
```

- [ ] **Step 2: Build + commit**

```bash
go build ./services/api-gateway/...
git add services/api-gateway/usecase/gateway.go
git commit -m "feat(api-gateway): add DeclineOffer to usecase"
```

---

## Task 19: api-gateway handler/grpc.go — DeclineOffer gRPC handler

**Files:**
- Modify: `services/api-gateway/handler/grpc.go`

- [ ] **Step 1: Add DeclineOffer to GatewayGRPCHandler**

In `services/api-gateway/handler/grpc.go`, update the `GatewayUseCase` interface and implement the handler:

```go
// In GatewayUseCase interface:
DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error

// Handler method:
func (h *GatewayGRPCHandler) DeclineOffer(ctx context.Context, req *gatewayv1.DeclineOfferRequest) (*gatewayv1.DeclineOfferResponse, error) {
	if req.TaskId == "" || req.WorkerId == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and worker_id are required")
	}
	params := domain.DeclineOfferParams{
		TaskID:   req.TaskId,
		WorkerID: req.WorkerId,
		Reason:   req.Reason,
	}
	if err := h.uc.DeclineOffer(ctx, params); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &gatewayv1.DeclineOfferResponse{Ok: true}, nil
}
```

- [ ] **Step 2: Build + commit**

```bash
go build ./services/api-gateway/...
git add services/api-gateway/handler/grpc.go
git commit -m "feat(api-gateway): implement DeclineOffer gRPC handler"
```

---

## Task 20: api-gateway handler/http.go + main.go — HTTP handler + route

**Files:**
- Modify: `services/api-gateway/handler/http.go`
- Modify: `services/api-gateway/main.go`

- [ ] **Step 1: Add HTTP handler**

In `services/api-gateway/handler/http.go`, add `HandleDeclineOffer`:

```go
// HandleDeclineOffer handles POST /api/v1/tasks/{task_id}/decline-offer
// worker_id is sourced from the JWT Authorization header, NOT from the request body.
func (h *HTTPHandler) HandleDeclineOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	taskID := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
	taskID = strings.TrimSuffix(taskID, "/decline-offer")
	if taskID == "" {
		http.Error(w, "task_id required", http.StatusBadRequest)
		return
	}

	workerID := extractWorkerIDFromJWT(r)
	if workerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var body struct {
		Reason string `json:"reason"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	params := domain.DeclineOfferParams{
		TaskID:   taskID,
		WorkerID: workerID,
		Reason:   body.Reason,
	}
	if err := h.uc.DeclineOffer(r.Context(), params); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// extractWorkerIDFromJWT extracts worker_id from JWT Bearer token.
// Returns empty string if the token is missing or malformed.
func extractWorkerIDFromJWT(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return ""
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	// JWT is header.payload.signature — decode payload (base64url, no padding)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	return claims.WorkerID
}
```

Add necessary imports: `"encoding/base64"`, `"strings"`.

- [ ] **Step 2: Register route in main.go**

In `services/api-gateway/main.go`, register the decline-offer route. The existing pattern uses `mux.HandleFunc("/api/v1/tasks/", handleGetTask)`. Add a more-specific handler for the decline-offer path:

```go
mux.HandleFunc("/api/v1/tasks/", func(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/decline-offer") {
		httpHandler.HandleDeclineOffer(w, r)
		return
	}
	httpHandler.HandleGetTask(w, r)
})
```

(Replace the existing single-handler registration for `/api/v1/tasks/`.)

- [ ] **Step 3: Write a route test**

Add `services/api-gateway/handler/http_decline_test.go`:

```go
package handler_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/handler"
)

type fakeGatewayUC struct {
	lastParams domain.DeclineOfferParams
}

func (f *fakeGatewayUC) CreateTask(ctx context.Context, params domain.CreateTaskParams) (*domain.Task, error) {
	return nil, nil
}
func (f *fakeGatewayUC) GetTask(ctx context.Context, id string) (*domain.Task, error) { return nil, nil }
func (f *fakeGatewayUC) ListTasks(ctx context.Context) ([]*domain.Task, error)        { return nil, nil }
func (f *fakeGatewayUC) DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error {
	f.lastParams = params
	return nil
}

func makeJWT(workerID string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	claims, _ := json.Marshal(map[string]string{"worker_id": workerID})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	return header + "." + payload + ".sig"
}

func TestDeclineOfferRoute_HitsCorrectPath(t *testing.T) {
	uc := &fakeGatewayUC{}
	h := handler.NewHTTPHandler(uc)

	body := `{"reason":"not interested"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/task-42/decline-offer", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+makeJWT("worker-7"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.HandleDeclineOffer(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if uc.lastParams.TaskID != "task-42" {
		t.Errorf("expected task_id=task-42, got %q", uc.lastParams.TaskID)
	}
	if uc.lastParams.WorkerID != "worker-7" {
		t.Errorf("expected worker_id=worker-7 from JWT, got %q", uc.lastParams.WorkerID)
	}
}

func TestDeclineOfferRoute_MissingJWT(t *testing.T) {
	uc := &fakeGatewayUC{}
	h := handler.NewHTTPHandler(uc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/task-42/decline-offer", nil)
	w := httptest.NewRecorder()

	h.HandleDeclineOffer(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./services/api-gateway/...
```

Expected: PASS.

- [ ] **Step 5: Build everything**

```bash
go build ./...
```

Expected: OK.

- [ ] **Step 6: Commit**

```bash
git add services/api-gateway/handler/ services/api-gateway/main.go
git commit -m "feat(api-gateway): HTTP POST /api/v1/tasks/{id}/decline-offer with JWT worker_id extraction"
```

---

## Task 21: ADR — Decline-offer JWT auth

**Files:**
- Create: `docs/adr/ADR-001-decline-offer-jwt-auth.md`

- [ ] **Step 1: Write ADR**

Create `docs/adr/ADR-001-decline-offer-jwt-auth.md`:

```markdown
# ADR-001: DeclineOffer worker_id sourced from JWT, not request body

**Status:** Accepted  
**Date:** 2026-06-11

## Context

The DeclineOffer endpoint must verify that only the currently assigned worker can decline an offer. The worker_id must come from a trusted source, not from user-controlled input.

## Decision

The api-gateway extracts `worker_id` from the JWT `Authorization: Bearer <token>` header. The HTTP request body carries only `reason`. The api-gateway then forwards `worker_id` to task-service via gRPC `DeclineOfferRequest.worker_id`.

## Consequences

- Task-service trusts `worker_id` from api-gateway (internal service, no auth boundary between them).
- The HTTP body schema is minimal (`{"reason": "..."}`) — no PII in the body.
- JWT verification (signature validation) is deferred to a future auth middleware; current implementation decodes the payload without verification (acceptable for this demo monorepo).
```

- [ ] **Step 2: Commit**

```bash
git add docs/adr/ADR-001-decline-offer-jwt-auth.md
git commit -m "docs(adr): ADR-001 decline-offer JWT auth approach"
```

---

## Self-Review Checklist

After writing the above plan, check against the archplan:

- [x] `city_id` field threaded through proto → domain → usecase → outbox payload → subscriber → matching (Task 1,2,4,11)
- [x] `offer.declined` emit site in Task 4 `DeclineOffer` on every reassignment path
- [x] `task.failed` emit sites in Task 4 (limit) and Task 5 (exhausted), and matching-service (Task 10 match.exhausted)
- [x] `match.found` subscriber in task-service (Task 5) — idempotent by usecase
- [x] `match.exhausted` subscriber in task-service (Task 5)
- [x] Snapshot taken exactly once at `task.created` → stored as candidates in `CompleteWithEvent` (Task 8,10)
- [x] `CreateAttemptPendingIfAbsent` for per-attempt dedup key `task_id:attempt` (Task 8)
- [x] Geo tie-breaking: `GetDistancesBatch` called once per `buildCandidates`, degraded on nil/error (Task 9,10)
- [x] `SortCandidatesByGeo` exported for direct unit testing (Task 10)
- [x] MatchID-only dedup in notification-service (Task 14)
- [x] `client_id` and `attempt` in `match.found` payload (Task 10 `buildMatchFoundPayload`)
- [x] JWT extraction in api-gateway HTTP handler (Task 20)
- [x] HTTP route `/api/v1/tasks/{id}/decline-offer` registered (Task 20)
- [x] ADR for JWT auth (Task 21)
- [x] All 15 edge-case tests have real implementations (Tasks 4,5,10,14,15)
- [x] Seed data in `MemoryTaskRepository` needs `CityID` populated — fix in Task 3 `NewMemoryTaskRepository`
