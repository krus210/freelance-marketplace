# Smart Task Reassignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a freelancer rejects a task offer, automatically re-offer to the next ranked candidate (up to 3 reassignments), then mark the task failed and notify the client.

**Architecture:** `DeclineOffer(taskId, workerId)` on api-gateway publishes `offer.declined` to NATS → matching-service picks `candidates[reassignmentCount]` from the stored sorted `MatchResult` → publishes a new `match.found` → if exhausted, task-service marks the task `failed` and publishes `task.failed`. Distance tie-breaking (rating desc, distance asc) is applied once during initial matching and the sorted candidate list is reused as a stable offer queue.

**Tech Stack:** Go, gRPC/protobuf (buf), NATS JetStream, in-memory repositories, standard `testing` package.

**Spec:** `docs/superpowers/specs/2026-04-22-smart-task-reassignment-design.md`

---

## File Map

**Create:**
- `services/task-service/domain/models_test.go`
- `services/task-service/usecase/task_test.go`
- `services/matching-service/repository/memory_test.go`
- `services/matching-service/usecase/matching_test.go`
- `services/matching-service/gateway/geo.go`
- `services/matching-service/gateway/task.go`

**Modify:**
- `proto/api-gateway/v1/gateway.proto`
- `proto/task/v1/task.proto`
- `services/task-service/domain/models.go`
- `services/task-service/repository/memory.go`
- `services/task-service/usecase/task.go`
- `services/task-service/handler/grpc.go`
- `services/matching-service/domain/models.go`
- `services/matching-service/repository/memory.go`
- `services/matching-service/gateway/worker_facade.go`
- `services/matching-service/usecase/matching.go`
- `services/matching-service/infra/subscriber.go`
- `services/matching-service/main.go`
- `services/api-gateway/handler/grpc.go`
- `services/api-gateway/main.go`
- `services/notification-service/usecase/notification.go`
- `services/notification-service/infra/subscriber.go`
- `services/notification-service/main.go`

---

## Task 1: Proto changes + code generation

**Files:**
- Modify: `proto/api-gateway/v1/gateway.proto`
- Modify: `proto/task/v1/task.proto`

- [ ] **Step 1: Add DeclineOffer to gateway.proto**

Add after the `ListTasks` RPC and its messages:

```protobuf
rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
```

Add new messages at the end of the file:

```protobuf
message DeclineOfferRequest {
  string task_id = 1;
  string worker_id = 2;
}

message DeclineOfferResponse {
  bool success = 1;
}
```

- [ ] **Step 2: Add RecordRejection to task.proto**

Add after the `ListTasks` RPC:

```protobuf
rpc RecordRejection(RecordRejectionRequest) returns (RecordRejectionResponse);
```

Add new messages at the end of the file:

```protobuf
message RecordRejectionRequest {
  string task_id = 1;
  string worker_id = 2;
}

message RecordRejectionResponse {
  int32 reassignment_count = 1;
  string status = 2;
}
```

- [ ] **Step 3: Regenerate code**

```bash
make proto
```

Expected: no errors. Check that `gen/api-gateway/v1/` and `gen/task/v1/` have updated files containing `DeclineOffer` and `RecordRejection`.

```bash
grep -r "DeclineOffer" gen/api-gateway/v1/
grep -r "RecordRejection" gen/task/v1/
```

- [ ] **Step 4: Verify build**

```bash
go build ./...
```

Expected: compilation errors for unimplemented methods (the new RPCs are not yet in the handler structs). This is expected at this point — the errors confirm the generated interfaces are in place.

- [ ] **Step 5: Commit**

```bash
git add proto/api-gateway/v1/gateway.proto proto/task/v1/task.proto gen/
git commit -m "feat: add DeclineOffer and RecordRejection proto RPCs"
```

---

## Task 2: task-service — domain model

**Files:**
- Modify: `services/task-service/domain/models.go`
- Create: `services/task-service/domain/models_test.go`

- [ ] **Step 1: Write failing tests**

Create `services/task-service/domain/models_test.go`:

```go
package domain_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

func TestRecordRejection_incrementsCount(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	dup := task.RecordRejection("worker-1")
	if dup {
		t.Fatal("expected not a duplicate on first call")
	}
	if task.ReassignmentCount != 1 {
		t.Fatalf("expected count 1, got %d", task.ReassignmentCount)
	}
}

func TestRecordRejection_idempotent(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	task.RecordRejection("worker-1")
	dup := task.RecordRejection("worker-1")
	if !dup {
		t.Fatal("expected duplicate on second call with same worker")
	}
	if task.ReassignmentCount != 1 {
		t.Fatalf("expected count still 1, got %d", task.ReassignmentCount)
	}
}

func TestExhaustedCandidates(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	for i, id := range []string{"w1", "w2", "w3"} {
		task.RecordRejection(id)
		if i < 2 && task.ExhaustedCandidates() {
			t.Fatalf("should not be exhausted at count %d", task.ReassignmentCount)
		}
	}
	if !task.ExhaustedCandidates() {
		t.Fatal("expected exhausted at count 3")
	}
}

func TestFail_setsStatus(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	task.Fail()
	if task.Status != domain.TaskStatusFailed {
		t.Fatalf("expected status 'failed', got %q", task.Status)
	}
}
```

- [ ] **Step 2: Run tests — expect failure**

```bash
go test ./services/task-service/domain/... -v
```

Expected: FAIL — `RecordRejection`, `ExhaustedCandidates`, `Fail` undefined.

- [ ] **Step 3: Update domain/models.go**

Add to the constants block:

```go
const maxReassignments = 3
```

Add `RejectedWorkerIDs` field and `TaskFailedEvent` to models.go, and the new methods on `Task`:

```go
type Task struct {
	ID                string
	Description       string
	ClientID          string
	City              string
	Status            string
	AssignedWorkerID  string
	ReassignmentCount int32
	RejectedWorkerIDs []string
}
```

Add after the existing `Assign()` method:

```go
// RecordRejection records a worker rejection and increments ReassignmentCount.
// Returns true if the worker was already recorded (idempotent duplicate).
func (t *Task) RecordRejection(workerID string) bool {
	for _, id := range t.RejectedWorkerIDs {
		if id == workerID {
			return true
		}
	}
	t.RejectedWorkerIDs = append(t.RejectedWorkerIDs, workerID)
	t.ReassignmentCount++
	return false
}

func (t *Task) ExhaustedCandidates() bool {
	return t.ReassignmentCount > maxReassignments
}

func (t *Task) Fail() {
	t.Status = TaskStatusFailed
}
```

Add new event type after `TaskCreatedEvent`:

```go
type TaskFailedEvent struct {
	TaskID   string
	ClientID string
}
```

- [ ] **Step 4: Run tests — expect pass**

```bash
go test ./services/task-service/domain/... -v
```

Expected: PASS for all 4 tests.

- [ ] **Step 5: Commit**

```bash
git add services/task-service/domain/
git commit -m "feat(task-service): add RecordRejection, Fail, RejectedWorkerIDs to Task domain"
```

---

## Task 3: task-service — repository UpdateWithEvent + Update

**Files:**
- Modify: `services/task-service/repository/memory.go`

- [ ] **Step 1: Deep-copy RejectedWorkerIDs in existing GetByID**

In `services/task-service/repository/memory.go`, update `GetByID` to deep-copy the new slice field. Replace the return inside `GetByID`:

```go
func (r *MemoryTaskRepository) GetByID(id string) (*domain.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	task, ok := r.tasks[id]
	if !ok {
		return nil, fmt.Errorf("task %s not found", id)
	}
	cp := *task
	cp.RejectedWorkerIDs = append([]string(nil), task.RejectedWorkerIDs...)
	return &cp, nil
}
```

- [ ] **Step 2: Add UpdateWithEvent and Update to memory.go**

Add after the updated `GetByID` method:

```go
// UpdateWithEvent saves an existing task and atomically appends an outbox event.
// Pass an empty subject and nil payload to update without emitting an event.
func (r *MemoryTaskRepository) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.tasks[task.ID]; !ok {
		return fmt.Errorf("task %s not found", task.ID)
	}

	cp := *task
	cp.RejectedWorkerIDs = append([]string(nil), task.RejectedWorkerIDs...)
	r.tasks[task.ID] = &cp

	if subject != "" {
		r.evtSeq++
		r.outbox = append(r.outbox, &domain.OutboxEvent{
			ID:      fmt.Sprintf("evt-%d", r.evtSeq),
			Subject: subject,
			Payload: payload,
		})
	}
	return nil
}

func (r *MemoryTaskRepository) Update(task *domain.Task) error {
	return r.UpdateWithEvent(task, "", nil)
}
```

- [ ] **Step 3: Build to verify no compile errors**

```bash
go build ./services/task-service/...
```

Expected: PASS (the new methods are not yet referenced by the interface, so no errors).

- [ ] **Step 4: Commit**

```bash
git add services/task-service/repository/memory.go
git commit -m "feat(task-service): add UpdateWithEvent and Update to repository, deep-copy RejectedWorkerIDs in GetByID"
```

---

## Task 4: task-service — RecordRejection usecase + handler

**Files:**
- Modify: `services/task-service/usecase/task.go`
- Modify: `services/task-service/handler/grpc.go`
- Create: `services/task-service/usecase/task_test.go`

- [ ] **Step 1: Write failing usecase tests**

Create `services/task-service/usecase/task_test.go`:

```go
package usecase_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

// fakeRepo is an in-memory stub that satisfies TaskRepository.
type fakeRepo struct {
	mu     sync.Mutex
	tasks  map[string]*domain.Task
	events []string
}

func newFakeRepo(tasks ...*domain.Task) *fakeRepo {
	r := &fakeRepo{tasks: make(map[string]*domain.Task)}
	for _, t := range tasks {
		cp := *t
		r.tasks[t.ID] = &cp
	}
	return r
}

func (r *fakeRepo) NextID() string { return "new-id" }

func (r *fakeRepo) CreateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *task
	r.tasks[task.ID] = &cp
	return nil
}

func (r *fakeRepo) GetByID(id string) (*domain.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tasks[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	cp := *t
	cp.RejectedWorkerIDs = append([]string(nil), t.RejectedWorkerIDs...)
	return &cp, nil
}

func (r *fakeRepo) List(clientID string) ([]domain.Task, error) { return nil, nil }

func (r *fakeRepo) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *task
	cp.RejectedWorkerIDs = append([]string(nil), task.RejectedWorkerIDs...)
	r.tasks[task.ID] = &cp
	if subject != "" {
		r.events = append(r.events, subject)
	}
	return nil
}

func (r *fakeRepo) Update(task *domain.Task) error {
	return r.UpdateWithEvent(task, "", nil)
}

func TestRecordRejection_incrementsCount(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	count, status, err := uc.RecordRejection("t1", "w1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected count 1, got %d", count)
	}
	if status != domain.TaskStatusOpen {
		t.Fatalf("expected status open, got %q", status)
	}
}

func TestRecordRejection_idempotent(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	uc.RecordRejection("t1", "w1")
	count, _, err := uc.RecordRejection("t1", "w1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected count still 1 after duplicate, got %d", count)
	}
}

func TestRecordRejection_failsTaskAfterThreeRejections(t *testing.T) {
	task := &domain.Task{ID: "t1", ClientID: "c1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	for _, wid := range []string{"w1", "w2", "w3"} {
		uc.RecordRejection("t1", wid)
	}
	_, taskStatus, err := uc.RecordRejection("t1", "w4")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if taskStatus != domain.TaskStatusFailed {
		t.Fatalf("expected status failed, got %q", taskStatus)
	}

	found := false
	for _, e := range repo.events {
		if e == "task.failed" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected task.failed outbox event to be emitted")
	}
}

func TestRecordRejection_alreadyFailed(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusFailed, ReassignmentCount: 4}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	count, status, err := uc.RecordRejection("t1", "w1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != domain.TaskStatusFailed {
		t.Fatalf("expected failed status, got %q", status)
	}
	if count != 4 {
		t.Fatalf("expected count unchanged at 4, got %d", count)
	}
}
```

- [ ] **Step 2: Run tests — expect failure**

```bash
go test ./services/task-service/usecase/... -v
```

Expected: FAIL — `RecordRejection` method undefined on `TaskUseCase`, `UpdateWithEvent`/`Update` not in `TaskRepository` interface.

- [ ] **Step 3: Extend TaskRepository interface in usecase/task.go**

Add two new methods to the `TaskRepository` interface:

```go
type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	Update(task *domain.Task) error
}
```

Add the constant and the new use-case method (add after `ListTasks`):

```go
const natsSubjectTaskFailed = "task.failed"
```

```go
func (uc *TaskUseCase) RecordRejection(taskID, workerID string) (int32, string, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return 0, "", err
	}

	if task.Status == domain.TaskStatusFailed {
		return task.ReassignmentCount, task.Status, nil
	}

	if task.RecordRejection(workerID) {
		return task.ReassignmentCount, task.Status, nil
	}

	if task.ExhaustedCandidates() {
		task.Fail()
		payload, _ := json.Marshal(struct {
			TaskID   string `json:"task_id"`
			ClientID string `json:"client_id"`
		}{TaskID: task.ID, ClientID: task.ClientID})
		if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
			return 0, "", err
		}
	} else {
		if err := uc.repo.Update(task); err != nil {
			return 0, "", err
		}
	}

	return task.ReassignmentCount, task.Status, nil
}
```

Make sure `encoding/json` is in the imports of `usecase/task.go`.

- [ ] **Step 4: Run tests — expect pass**

```bash
go test ./services/task-service/usecase/... -v
```

Expected: PASS for all 4 tests.

- [ ] **Step 5: Add RecordRejection gRPC handler in handler/grpc.go**

Extend the `TaskUseCase` interface in handler/grpc.go:

```go
type TaskUseCase interface {
	CreateTask(description, clientID, city string) (string, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks(clientID string) ([]domain.Task, error)
	RecordRejection(taskID, workerID string) (int32, string, error)
}
```

Add the handler method:

```go
func (h *TaskHandler) RecordRejection(ctx context.Context, req *taskv1.RecordRejectionRequest) (*taskv1.RecordRejectionResponse, error) {
	count, taskStatus, err := h.uc.RecordRejection(req.GetTaskId(), req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "record rejection: %v", err)
	}
	return &taskv1.RecordRejectionResponse{
		ReassignmentCount: count,
		Status:            taskStatus,
	}, nil
}
```

- [ ] **Step 6: Build and verify**

```bash
go build ./services/task-service/...
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add services/task-service/
git commit -m "feat(task-service): implement RecordRejection usecase and gRPC handler"
```

---

## Task 5: matching-service — domain, repository GetByTaskID, AppendOutboxEvent

**Files:**
- Modify: `services/matching-service/domain/models.go`
- Modify: `services/matching-service/repository/memory.go`
- Create: `services/matching-service/repository/memory_test.go`

- [ ] **Step 1: Write failing repository test**

Create `services/matching-service/repository/memory_test.go`:

```go
package repository_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/repository"
)

func TestGetByTaskID_found(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-42")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{
		{WorkerID: "w1", Name: "Alice", Score: 4.5},
	}, []byte(`{}`), "match.found")

	result, err := repo.GetByTaskID("task-42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.TaskID != "task-42" {
		t.Fatalf("expected task-42, got %q", result.TaskID)
	}
	if len(result.Candidates) != 1 || result.Candidates[0].WorkerID != "w1" {
		t.Fatal("wrong candidates in result")
	}
}

func TestGetByTaskID_notFound(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	_, err := repo.GetByTaskID("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestAppendOutboxEvent_publishedByPoller(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	repo.AppendOutboxEvent("test.subject", []byte(`{"key":"value"}`))

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Subject != "test.subject" {
		t.Fatalf("expected subject test.subject, got %q", events[0].Subject)
	}
}
```

- [ ] **Step 2: Run tests — expect failure**

```bash
go test ./services/matching-service/repository/... -v
```

Expected: FAIL — `GetByTaskID` and `AppendOutboxEvent` undefined.

- [ ] **Step 3: Add CityID to domain.WorkerInfo**

In `services/matching-service/domain/models.go`, update `WorkerInfo`:

```go
type WorkerInfo struct {
	ID     string
	Name   string
	Skills []string
	CityID string
}
```

- [ ] **Step 4: Add GetByTaskID and AppendOutboxEvent to repository**

In `services/matching-service/repository/memory.go`, add after `GetByID`:

```go
func (r *MemoryMatchRepository) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, result := range r.results {
		if result.TaskID == taskID {
			cp := *result
			cp.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
			return &cp, nil
		}
	}
	return nil, domain.NewMatchNotFound(taskID)
}

func (r *MemoryMatchRepository) AppendOutboxEvent(subject string, payload []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	evtID := r.nextEventID()
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      evtID,
		Subject: subject,
		Payload: payload,
	})
}
```

- [ ] **Step 5: Run tests — expect pass**

```bash
go test ./services/matching-service/repository/... -v
```

Expected: PASS for all 3 tests.

- [ ] **Step 6: Commit**

```bash
git add services/matching-service/domain/models.go services/matching-service/repository/
git commit -m "feat(matching-service): add CityID to WorkerInfo, GetByTaskID and AppendOutboxEvent to repo"
```

---

## Task 6: matching-service — geo and task gateways + update worker_facade gateway

**Files:**
- Create: `services/matching-service/gateway/geo.go`
- Create: `services/matching-service/gateway/task.go`
- Modify: `services/matching-service/gateway/worker_facade.go`

- [ ] **Step 1: Create gateway/geo.go**

```go
package gateway

import (
	"context"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

// GetDistancesBatch returns distances (km) for each (cityFrom, cityTo) pair.
// Both city IDs must be valid city IDs as used throughout the system.
func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs [][2]string) ([]float64, error) {
	distPairs := make([]*geov1.DistancePair, 0, len(pairs))
	for _, p := range pairs {
		distPairs = append(distPairs, &geov1.DistancePair{CityFrom: p[0], CityTo: p[1]})
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: distPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
```

- [ ] **Step 2: Create gateway/task.go**

```go
package gateway

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
)

type TaskGateway struct {
	client taskv1.TaskServiceClient
}

func NewTaskGateway(client taskv1.TaskServiceClient) *TaskGateway {
	return &TaskGateway{client: client}
}

func (g *TaskGateway) RecordRejection(ctx context.Context, taskID, workerID string) (int32, string, error) {
	resp, err := g.client.RecordRejection(ctx, &taskv1.RecordRejectionRequest{
		TaskId:   taskID,
		WorkerId: workerID,
	})
	if err != nil {
		return 0, "", err
	}
	return resp.GetReassignmentCount(), resp.GetStatus(), nil
}
```

- [ ] **Step 3: Update gateway/worker_facade.go to extract CityID**

In the `SearchBySkills` method, update the struct mapping from:

```go
workers = append(workers, domain.WorkerInfo{
    ID:     w.GetId(),
    Name:   w.GetName(),
    Skills: w.GetSkills(),
})
```

to:

```go
workers = append(workers, domain.WorkerInfo{
    ID:     w.GetId(),
    Name:   w.GetName(),
    Skills: w.GetSkills(),
    CityID: w.GetCityId(),
})
```

- [ ] **Step 4: Build to verify**

```bash
go build ./services/matching-service/...
```

Expected: PASS (new gateways compile, CityID field is now populated).

- [ ] **Step 5: Commit**

```bash
git add services/matching-service/gateway/
git commit -m "feat(matching-service): add geo and task gateways, extract CityID from worker-facade"
```

---

## Task 7: matching-service — usecase (distance tie-breaking + ProcessOfferDeclined)

**Files:**
- Modify: `services/matching-service/usecase/matching.go`
- Create: `services/matching-service/usecase/matching_test.go`

- [ ] **Step 1: Write failing usecase tests**

Create `services/matching-service/usecase/matching_test.go`:

```go
package usecase_test

import (
	"context"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

// --- fakes ---

type fakeMatchRepo struct {
	results map[string]*domain.MatchResult
	events  []string
}

func newFakeMatchRepo() *fakeMatchRepo {
	return &fakeMatchRepo{results: make(map[string]*domain.MatchResult)}
}

func (r *fakeMatchRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	for id, res := range r.results {
		if res.TaskID == taskID {
			return id, res.Status == domain.MatchStatusCompleted
		}
	}
	mid := "match-" + taskID
	r.results[mid] = &domain.MatchResult{MatchID: mid, TaskID: taskID, Status: domain.MatchStatusPending}
	return mid, false
}

func (r *fakeMatchRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	res, ok := r.results[matchID]
	if !ok || res.Status == domain.MatchStatusCompleted {
		return false
	}
	res.Candidates = candidates
	res.Status = domain.MatchStatusCompleted
	r.events = append(r.events, subject)
	return true
}

func (r *fakeMatchRepo) GetByID(id string) (*domain.MatchResult, error) {
	res, ok := r.results[id]
	if !ok {
		return nil, domain.NewMatchNotFound(id)
	}
	cp := *res
	cp.Candidates = append([]domain.MatchCandidate(nil), res.Candidates...)
	return &cp, nil
}

func (r *fakeMatchRepo) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	for _, res := range r.results {
		if res.TaskID == taskID {
			cp := *res
			cp.Candidates = append([]domain.MatchCandidate(nil), res.Candidates...)
			return &cp, nil
		}
	}
	return nil, domain.NewMatchNotFound(taskID)
}

func (r *fakeMatchRepo) AppendOutboxEvent(subject string, payload []byte) {
	r.events = append(r.events, subject)
}

func (r *fakeMatchRepo) PollEvents() []domain.OutboxEvent  { return nil }
func (r *fakeMatchRepo) MarkPublished(eventID string)      {}

type fakeAnalyzer struct{}

func (a *fakeAnalyzer) AnalyzeText(_ context.Context, _ string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"plumbing"}}, nil
}

type fakeSearcher struct {
	workers []domain.WorkerInfo
}

func (s *fakeSearcher) SearchBySkills(_ context.Context, _ []string, _ int) ([]domain.WorkerInfo, error) {
	return s.workers, nil
}

type fakeRatings struct {
	ratings map[string]float64
}

func (r *fakeRatings) GetAverageRating(_ context.Context, workerID string) (float64, error) {
	return r.ratings[workerID], nil
}

type fakeGeo struct{}

func (g *fakeGeo) GetDistancesBatch(_ context.Context, pairs [][2]string) ([]float64, error) {
	// return 100km for all pairs
	dists := make([]float64, len(pairs))
	for i := range dists {
		dists[i] = 100.0
	}
	return dists, nil
}

type fakeTaskSvc struct {
	count  int32
	status string
}

func (t *fakeTaskSvc) RecordRejection(_ context.Context, _, _ string) (int32, string, error) {
	t.count++
	if t.count > 3 {
		t.status = "failed"
	} else {
		t.status = "open"
	}
	return t.count, t.status, nil
}

// --- tests ---

func buildUC(repo *fakeMatchRepo, workers []domain.WorkerInfo, ratings map[string]float64, taskSvc *fakeTaskSvc) *usecase.MatchingUseCase {
	return usecase.NewMatchingUseCase(repo, &fakeAnalyzer{}, &fakeSearcher{workers: workers}, &fakeRatings{ratings: ratings}, &fakeGeo{}, taskSvc)
}

func TestProcessOfferDeclined_picksNextCandidate(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", CityID: "city-1"},
		{ID: "w2", Name: "Bob", CityID: "city-2"},
	}
	ratings := map[string]float64{"w1": 4.5, "w2": 4.0}
	taskSvc := &fakeTaskSvc{}

	uc := buildUC(repo, workers, ratings, taskSvc)
	uc.ProcessTaskCreated("task-1", "fix faucet", "city-moscow")

	repo.events = nil
	uc.ProcessOfferDeclined("task-1", "w1")

	if len(repo.events) == 0 {
		t.Fatal("expected match.found event after decline")
	}
	if repo.events[0] != "match.found" {
		t.Fatalf("expected match.found, got %q", repo.events[0])
	}
}

func TestProcessOfferDeclined_stopsWhenFailed(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", CityID: "c1"},
		{ID: "w2", Name: "Bob", CityID: "c2"},
		{ID: "w3", Name: "Carol", CityID: "c3"},
		{ID: "w4", Name: "Dave", CityID: "c4"},
	}
	ratings := map[string]float64{"w1": 4.5, "w2": 4.0, "w3": 3.5, "w4": 3.0}
	taskSvc := &fakeTaskSvc{}

	uc := buildUC(repo, workers, ratings, taskSvc)
	uc.ProcessTaskCreated("task-2", "fix faucet", "city-moscow")

	// exhaust candidates: 3 rejections → taskSvc returns failed on 4th call
	for i, wid := range []string{"w1", "w2", "w3"} {
		repo.events = nil
		uc.ProcessOfferDeclined("task-2", wid)
		_ = i
	}
	// 4th rejection: taskSvc returns failed → no match.found should be emitted
	repo.events = nil
	uc.ProcessOfferDeclined("task-2", "w4")

	for _, e := range repo.events {
		if e == "match.found" {
			t.Fatal("should not emit match.found when task is failed")
		}
	}
}
```

- [ ] **Step 2: Run tests — expect failure**

```bash
go test ./services/matching-service/usecase/... -v
```

Expected: FAIL — `NewMatchingUseCase` signature mismatch (no geo/taskSvc params), `ProcessOfferDeclined` undefined.

- [ ] **Step 3: Update usecase/matching.go**

Replace the current file with the following (keep all existing logic, add new interfaces, new constructor params, distance tie-breaking, and `ProcessOfferDeclined`):

```go
package usecase

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	searchBySkillsLimit   = 10
	natsSubjectMatchFound = "match.found"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool
	GetByID(id string) (*domain.MatchResult, error)
	GetByTaskID(taskID string) (*domain.MatchResult, error)
	AppendOutboxEvent(subject string, payload []byte)
}

type SkillAnalyzer interface {
	AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error)
}

type WorkerSearcher interface {
	SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error)
}

type RatingProvider interface {
	GetAverageRating(ctx context.Context, workerID string) (float64, error)
}

type GeoService interface {
	GetDistancesBatch(ctx context.Context, pairs [][2]string) ([]float64, error)
}

type TaskService interface {
	RecordRejection(ctx context.Context, taskID, workerID string) (reassignmentCount int32, status string, err error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoService
	taskSvc  TaskService
}

func NewMatchingUseCase(
	repo MatchRepository,
	analyzer SkillAnalyzer,
	searcher WorkerSearcher,
	ratings RatingProvider,
	geo GeoService,
	taskSvc TaskService,
) *MatchingUseCase {
	return &MatchingUseCase{
		repo:     repo,
		analyzer: analyzer,
		searcher: searcher,
		ratings:  ratings,
		geo:      geo,
		taskSvc:  taskSvc,
	}
}

type candidateEntry struct {
	workerID   string
	name       string
	cityID     string
	rating     float64
	distanceKm float64
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city string) {
	ctx := context.Background()
	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if alreadyCompleted {
		log.Printf("task %s already matched, skipping", taskID)
		return
	}

	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		log.Printf("failed to analyze task %s: %v", taskID, err)
		return
	}

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		log.Printf("failed to search workers for task %s: %v", taskID, err)
		return
	}
	if len(workers) == 0 {
		log.Printf("no workers found for task %s", taskID)
		return
	}

	candidates := make([]candidateEntry, 0, len(workers))
	for _, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, candidateEntry{
			workerID:   w.ID,
			name:       w.Name,
			cityID:     w.CityID,
			rating:     rating,
			distanceKm: math.Inf(1),
		})
	}
	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	pairs := make([][2]string, len(candidates))
	for i, c := range candidates {
		pairs[i] = [2]string{c.cityID, city}
	}
	distances, err := uc.geo.GetDistancesBatch(ctx, pairs)
	if err != nil {
		log.Printf("geo unavailable for task %s, using rating-only sort: %v", taskID, err)
	} else {
		for i := range candidates {
			if i < len(distances) {
				candidates[i].distanceKm = distances[i]
			}
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return candidates[i].distanceKm < candidates[j].distanceKm
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s, rating=%.2f, distance=%.1fkm", taskID, best.workerID, best.rating, best.distanceKm)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
		}
	}

	payload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{
		TaskID:     taskID,
		WorkerID:   best.workerID,
		WorkerName: best.name,
		MatchID:    matchID,
	})
	if err != nil {
		log.Printf("failed to marshal match.found for task %s: %v", taskID, err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, natsSubjectMatchFound) {
		log.Printf("task %s: match %s already completed, skipping", taskID, matchID)
	}
}

func (uc *MatchingUseCase) ProcessOfferDeclined(taskID, workerID string) {
	ctx := context.Background()

	count, taskStatus, err := uc.taskSvc.RecordRejection(ctx, taskID, workerID)
	if err != nil {
		log.Printf("ProcessOfferDeclined: failed to record rejection for task %s: %v", taskID, err)
		return
	}

	if taskStatus == "failed" {
		log.Printf("task %s failed after %d rejections", taskID, count)
		return
	}

	result, err := uc.repo.GetByTaskID(taskID)
	if err != nil {
		log.Printf("ProcessOfferDeclined: match result not found for task %s: %v", taskID, err)
		return
	}

	if int(count) >= len(result.Candidates) {
		log.Printf("ProcessOfferDeclined: candidates exhausted for task %s (count=%d, candidates=%d)", taskID, count, len(result.Candidates))
		return
	}

	next := result.Candidates[count]
	payload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{
		TaskID:     taskID,
		WorkerID:   next.WorkerID,
		WorkerName: next.Name,
		MatchID:    result.MatchID,
	})
	if err != nil {
		log.Printf("ProcessOfferDeclined: failed to marshal match.found for task %s: %v", taskID, err)
		return
	}

	uc.repo.AppendOutboxEvent(natsSubjectMatchFound, payload)
	log.Printf("reassigned task %s to worker %s (reassignment #%d)", taskID, next.WorkerID, count)
}

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city)
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}
```

- [ ] **Step 4: Run tests — expect pass**

```bash
go test ./services/matching-service/usecase/... -v
```

Expected: PASS for both tests.

- [ ] **Step 5: Fix main.go temporarily to keep the build green**

In `services/matching-service/main.go`, update the `NewMatchingUseCase` call to pass `nil` for the two new arguments (will be replaced with real gateways in Task 8):

```go
uc := usecase.NewMatchingUseCase(repo, analyzerGW, searcherGW, ratingsGW, nil, nil)
```

- [ ] **Step 6: Build to verify**

```bash
go build ./services/matching-service/...
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add services/matching-service/usecase/ services/matching-service/main.go
git commit -m "feat(matching-service): add distance tie-breaking and ProcessOfferDeclined to usecase"
```

---

## Task 8: matching-service — subscriber + main.go wiring

**Files:**
- Modify: `services/matching-service/infra/subscriber.go`
- Modify: `services/matching-service/main.go`

- [ ] **Step 1: Add SubscribeOfferDeclined to infra/subscriber.go**

Add these constants and types after the existing `natsSubjectTaskCreated` constant:

```go
const natsSubjectOfferDeclined = "offer.declined"

type natsOfferDeclinedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
}

type OfferDeclinedHandler interface {
	ProcessOfferDeclined(taskID, workerID string)
}
```

Add this method to `NATSSubscriber`:

```go
func (s *NATSSubscriber) SubscribeOfferDeclined(handler OfferDeclinedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferDeclined, func(msg *nats.Msg) {
		var payload natsOfferDeclinedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.declined: %v", err)
			return
		}
		handler.ProcessOfferDeclined(payload.TaskID, payload.WorkerID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferDeclined)
	return nil
}
```

- [ ] **Step 2: Update main.go to wire geo-service, task-service, and new subscriber**

Replace the matching-service `main.go` with the following (preserving all existing constants and logic, adding new connections):

```go
package main

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/nats-io/nats.go"
	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	matchingv1 "github.com/sskorolev/freelance-marketplace/gen/matching/v1"
	reviewv1 "github.com/sskorolev/freelance-marketplace/gen/review/v1"
	skillanalyzerv1 "github.com/sskorolev/freelance-marketplace/gen/skill-analyzer/v1"
	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/gateway"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/infra"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

const (
	defaultPort              = "50053"
	defaultSkillAnalyzerAddr = "localhost:50059"
	defaultWorkerFacadeAddr  = "localhost:50054"
	defaultReviewServiceAddr = "localhost:50058"
	defaultGeoServiceAddr    = "localhost:50060"
	defaultTaskServiceAddr   = "localhost:50052"
	defaultNATSURL           = "nats://localhost:4222"
)

func main() {
	port := getEnvOrDefault("PORT", defaultPort)
	skillAnalyzerAddr := getEnvOrDefault("SKILL_ANALYZER_ADDR", defaultSkillAnalyzerAddr)
	workerFacadeAddr := getEnvOrDefault("WORKER_FACADE_ADDR", defaultWorkerFacadeAddr)
	reviewServiceAddr := getEnvOrDefault("REVIEW_SERVICE_ADDR", defaultReviewServiceAddr)
	geoServiceAddr := getEnvOrDefault("GEO_SERVICE_ADDR", defaultGeoServiceAddr)
	taskServiceAddr := getEnvOrDefault("TASK_SERVICE_ADDR", defaultTaskServiceAddr)
	natsURL := getEnvOrDefault("NATS_URL", defaultNATSURL)

	dialOpts := grpc.WithTransportCredentials(insecure.NewCredentials())

	skillAnalyzerConn, err := grpc.NewClient(skillAnalyzerAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to skill-analyzer: %v", err)
	}
	defer skillAnalyzerConn.Close()

	workerFacadeConn, err := grpc.NewClient(workerFacadeAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to worker-facade: %v", err)
	}
	defer workerFacadeConn.Close()

	reviewConn, err := grpc.NewClient(reviewServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to review-service: %v", err)
	}
	defer reviewConn.Close()

	geoConn, err := grpc.NewClient(geoServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to geo-service: %v", err)
	}
	defer geoConn.Close()

	taskConn, err := grpc.NewClient(taskServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to task-service: %v", err)
	}
	defer taskConn.Close()

	analyzerGW := gateway.NewSkillAnalyzerGateway(skillanalyzerv1.NewSkillAnalyzerServiceClient(skillAnalyzerConn))
	searcherGW := gateway.NewWorkerFacadeGateway(workerfacadev1.NewWorkerFacadeServiceClient(workerFacadeConn))
	ratingsGW := gateway.NewReviewGateway(reviewv1.NewReviewServiceClient(reviewConn))
	geoGW := gateway.NewGeoGateway(geov1.NewGeoServiceClient(geoConn))
	taskGW := gateway.NewTaskGateway(taskv1.NewTaskServiceClient(taskConn))

	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()
	}

	repo := repository.NewMemoryMatchRepository()
	uc := usecase.NewMatchingUseCase(repo, analyzerGW, searcherGW, ratingsGW, geoGW, taskGW)
	h := handler.NewMatchingHandler(uc)

	if nc != nil {
		subscriber := infra.NewNATSSubscriber(nc)
		if err := subscriber.SubscribeTaskCreated(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to task.created: %v", err)
		}
		if err := subscriber.SubscribeOfferDeclined(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to offer.declined: %v", err)
		}

		outbox := infra.NewOutboxPublisher(nc, repo)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go outbox.Start(ctx)
		log.Printf("outbox publisher started")
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	s := grpc.NewServer()
	matchingv1.RegisterMatchingServiceServer(s, h)
	reflection.Register(s)

	log.Printf("matching-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}

func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
```

- [ ] **Step 3: Build matching-service**

```bash
go build ./services/matching-service/...
```

Expected: PASS.

- [ ] **Step 5: Run all matching-service tests**

```bash
go test ./services/matching-service/... -v
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add services/matching-service/
git commit -m "feat(matching-service): wire geo/task gateways, subscribe to offer.declined"
```

---

## Task 9: api-gateway — DeclineOffer handler + NATS

**Files:**
- Modify: `services/api-gateway/handler/grpc.go`
- Modify: `services/api-gateway/main.go`

- [ ] **Step 1: Update handler/grpc.go — add NATS and DeclineOffer**

Add `encoding/json` to imports. Add `nc *nats.Conn` field and update the constructor:

```go
import (
	"context"
	"encoding/json"

	"github.com/nats-io/nats.go"
	gatewayv1 "github.com/sskorolev/freelance-marketplace/gen/api-gateway/v1"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GatewayGRPCHandler struct {
	gatewayv1.UnimplementedGatewayServiceServer
	uc GatewayUseCase
	nc *nats.Conn
}

func NewGatewayGRPCHandler(uc GatewayUseCase, nc *nats.Conn) *GatewayGRPCHandler {
	return &GatewayGRPCHandler{uc: uc, nc: nc}
}
```

Add the handler method:

```go
const natsSubjectOfferDeclined = "offer.declined"

func (h *GatewayGRPCHandler) DeclineOffer(ctx context.Context, req *gatewayv1.DeclineOfferRequest) (*gatewayv1.DeclineOfferResponse, error) {
	if req.GetTaskId() == "" || req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and worker_id are required")
	}
	if h.nc == nil {
		return nil, status.Error(codes.Unavailable, "messaging unavailable")
	}
	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
	}{TaskID: req.GetTaskId(), WorkerID: req.GetWorkerId()})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "marshal: %v", err)
	}
	if err := h.nc.Publish(natsSubjectOfferDeclined, payload); err != nil {
		return nil, status.Errorf(codes.Internal, "publish: %v", err)
	}
	return &gatewayv1.DeclineOfferResponse{Success: true}, nil
}
```

- [ ] **Step 2: Update main.go — add NATS, pass nc to handler**

Add NATS import and connection in `main()`. Change:

```go
grpcHandler := handler.NewGatewayGRPCHandler(uc)
```

to:

```go
natsURL := os.Getenv("NATS_URL")
if natsURL == "" {
    natsURL = "nats://localhost:4222"
}
var nc *nats.Conn
nc, err = nats.Connect(natsURL)
if err != nil {
    log.Printf("WARNING: failed to connect to NATS: %v (DeclineOffer will be unavailable)", err)
}
defer func() {
    if nc != nil {
        nc.Close()
    }
}()

grpcHandler := handler.NewGatewayGRPCHandler(uc, nc)
```

Add `"github.com/nats-io/nats.go"` to imports.

- [ ] **Step 3: Build and verify**

```bash
go build ./services/api-gateway/...
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add services/api-gateway/
git commit -m "feat(api-gateway): add DeclineOffer gRPC handler and NATS connection"
```

---

## Task 10: notification-service — task.failed subscriber + reassignment stub

**Files:**
- Modify: `services/notification-service/usecase/notification.go`
- Modify: `services/notification-service/infra/subscriber.go`
- Modify: `services/notification-service/main.go`

- [ ] **Step 1: Update usecase/notification.go**

Add `HandleTaskFailed` and update `HandleMatchFound` to log the reassignment stub:

```go
func (uc *NotificationUseCase) HandleMatchFound(event domain.MatchFoundEvent) {
	dedupKey := event.MatchID
	if dedupKey == "" {
		dedupKey = event.TaskID
	}
	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate match.found for %s, skipping", dedupKey)
		return
	}
	log.Printf("Sending offer to worker %s for task %s", event.WorkerID, event.TaskID)
	log.Printf("[STUB] client notified: task %s reassigned to worker %s", event.TaskID, event.WorkerID)
}

func (uc *NotificationUseCase) HandleTaskFailed(taskID, clientID string) {
	log.Printf("[STUB] client notified: task %s failed after 3 reassignments (client: %s)", taskID, clientID)
}
```

- [ ] **Step 2: Add SubscribeTaskFailed to infra/subscriber.go**

Add these types and the subscription method after the existing code:

```go
const natsSubjectTaskFailed = "task.failed"

type natsTaskFailedPayload struct {
	TaskID   string `json:"task_id"`
	ClientID string `json:"client_id"`
}

type TaskFailedHandler interface {
	HandleTaskFailed(taskID, clientID string)
}

func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload natsTaskFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		handler.HandleTaskFailed(payload.TaskID, payload.ClientID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
```

- [ ] **Step 3: Wire task.failed subscription in main.go**

In `main.go`, after `subscriber.SubscribeMatchFound(uc)`, add:

```go
if err := subscriber.SubscribeTaskFailed(uc); err != nil {
    log.Printf("WARNING: failed to subscribe to task.failed: %v", err)
}
```

- [ ] **Step 4: Build and run all tests**

```bash
go build ./services/notification-service/...
go test ./...
```

Expected: PASS for all packages.

- [ ] **Step 5: Commit**

```bash
git add services/notification-service/
git commit -m "feat(notification-service): add task.failed subscriber and client notification stubs"
```

---

## Task 11: Final integration check

- [ ] **Step 1: Full build**

```bash
make build
```

Expected: all 12 services build successfully with no errors.

- [ ] **Step 2: Run all tests**

```bash
go test ./...
```

Expected: PASS. All new tests in task-service and matching-service pass.

- [ ] **Step 3: Smoke test (requires NATS running)**

```bash
# Start NATS if not running
nats-server &

# Build fresh
make build

# Start services (in separate terminals or background)
./bin/geo-service &
./bin/worker-profile &
./bin/review-service &
./bin/skill-analyzer &
./bin/worker-facade &
./bin/task-service &
./bin/matching-service &
./bin/notification-service &
./bin/api-gateway &

sleep 2

# Create a task (triggers initial matching)
grpcurl -plaintext -d '{"description":"fix leaking faucet","client_id":"c1","city":"moscow"}' \
  localhost:50051 gateway.v1.GatewayService/CreateTask

# Note the task_id from the response, then decline the offer
grpcurl -plaintext -d '{"task_id":"<task_id>","worker_id":"worker-1"}' \
  localhost:50051 gateway.v1.GatewayService/DeclineOffer
```

Expected: notification-service logs show:
- `[STUB] client notified: task <id> reassigned to worker <next>`
- After 3+ declines: `[STUB] client notified: task <id> failed after 3 reassignments`

- [ ] **Step 4: Final commit**

```bash
git add .
git commit -m "feat: Smart Task Reassignment — complete implementation"
```
