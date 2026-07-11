# Smart Task Reassignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a freelancer rejects a task offer, automatically identify the next best freelancer (rating primary, distance tie-breaker) and trigger a new offer, with a max of 3 total offers before failing the task.

**Architecture:** Event-driven extension of existing NATS flow. notification-service receives rejections via new `RejectOffer` RPC, publishes `offer.rejected`. matching-service subscribes, picks next candidate from cached list, publishes `match.found` (reassignment) or `task.failed` (limit reached). task-service gains `IncrementReassignment` + `FailTask` RPCs. geo-service gains `GetCityByName` for distance tie-breaker.

**Tech Stack:** Go 1.25, gRPC, NATS, buf/protobuf, in-memory storage, standard library `testing`

## Global Constraints

- Go module: `github.com/sskorolev/freelance-marketplace` (single go.mod at repo root)
- All commands run from repo root: `/Users/sskorolev/freelance-marketplace`
- Proto generation: `make proto` (requires buf)
- Build: `go build ./...` or `make build`
- Test: `go test ./...`
- No test framework beyond standard library
- Interfaces declared by consumer (usecase declares repo interface, handler declares usecase interface)
- Repeated string literals extracted to constants
- In-memory storage with sync.Mutex
- Clean Architecture: handler -> usecase -> domain; repository/gateway implement usecase interfaces

---

### Task 1: Proto Changes + Regenerate

**Files:**
- Modify: `proto/geo/v1/geo.proto`
- Modify: `proto/task/v1/task.proto`
- Modify: `proto/notification/v1/notification.proto`
- Generated: `gen/geo/v1/geo.pb.go`, `gen/geo/v1/geo_grpc.pb.go`
- Generated: `gen/task/v1/task.pb.go`, `gen/task/v1/task_grpc.pb.go`
- Generated: `gen/notification/v1/notification.pb.go`, `gen/notification/v1/notification_grpc.pb.go`

**Interfaces:**
- Produces: `geov1.GetCityByNameRequest`, `geov1.GetCityByNameResponse`, `geov1.GeoServiceServer.GetCityByName`
- Produces: `taskv1.IncrementReassignmentRequest`, `taskv1.IncrementReassignmentResponse`, `taskv1.FailTaskRequest`, `taskv1.FailTaskResponse`, `taskv1.TaskServiceServer.IncrementReassignment`, `taskv1.TaskServiceServer.FailTask`
- Produces: `notificationv1.RejectOfferRequest`, `notificationv1.RejectOfferResponse`, `notificationv1.NotificationServiceServer.RejectOffer`

- [ ] **Step 1: Add GetCityByName to geo.proto**

Add after the `GetDistancesBatch` RPC (line 12) in `proto/geo/v1/geo.proto`:

```protobuf
  rpc GetCityByName(GetCityByNameRequest) returns (GetCityByNameResponse);
```

Add these messages at the end of the file:

```protobuf
message GetCityByNameRequest {
  string name = 1;
}

message GetCityByNameResponse {
  string city_id = 1;
  string name = 2;
  string region_id = 3;
  double latitude = 4;
  double longitude = 5;
}
```

- [ ] **Step 2: Add IncrementReassignment + FailTask to task.proto**

Add after the `ListTasks` RPC (line 10) in `proto/task/v1/task.proto`:

```protobuf
  rpc IncrementReassignment(IncrementReassignmentRequest) returns (IncrementReassignmentResponse);
  rpc FailTask(FailTaskRequest) returns (FailTaskResponse);
```

Add these messages at the end of the file:

```protobuf
message IncrementReassignmentRequest {
  string task_id = 1;
}

message IncrementReassignmentResponse {
  int32 reassignment_count = 1;
}

message FailTaskRequest {
  string task_id = 1;
}

message FailTaskResponse {
  bool success = 1;
}
```

- [ ] **Step 3: Add RejectOffer to notification.proto**

Add after the `SendNotification` RPC (line 9) in `proto/notification/v1/notification.proto`:

```protobuf
  rpc RejectOffer(RejectOfferRequest) returns (RejectOfferResponse);
```

Add these messages at the end of the file:

```protobuf
message RejectOfferRequest {
  string worker_id = 1;
  string task_id = 2;
  string reason = 3;
}

message RejectOfferResponse {
  bool accepted = 1;
}
```

- [ ] **Step 4: Regenerate proto stubs**

Run: `make proto`
Expected: no errors, generates updated `.pb.go` and `_grpc.pb.go` files

- [ ] **Step 5: Verify build compiles**

Run: `go build ./...`
Expected: compiles with no errors (existing code still works since new RPCs have `Unimplemented` prefix)

- [ ] **Step 6: Commit**

```bash
git add proto/ gen/
git commit -m "proto: add GetCityByName, IncrementReassignment, FailTask, RejectOffer RPCs"
```

---

### Task 2: geo-service — GetCityByName

**Files:**
- Modify: `services/geo-service/usecase/geo.go`
- Modify: `services/geo-service/repository/memory.go`
- Modify: `services/geo-service/handler/grpc.go`
- Test: `services/geo-service/usecase/geo_test.go`
- Test: `services/geo-service/repository/memory_test.go`

**Interfaces:**
- Consumes: `geov1.GetCityByNameRequest`, `geov1.GetCityByNameResponse` from Task 1
- Produces: `GeoRepository.GetCityByName(name string) (*domain.City, error)`, `GeoUseCase.GetCityByName(name string) (*domain.City, error)`

- [ ] **Step 1: Write failing test for repository GetCityByName**

Create `services/geo-service/repository/memory_test.go`:

```go
package repository

import (
	"testing"
)

func TestGetCityByName_Found(t *testing.T) {
	repo := NewMemoryRepo()
	city, err := repo.GetCityByName("Moscow")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
}

func TestGetCityByName_CaseInsensitive(t *testing.T) {
	repo := NewMemoryRepo()
	city, err := repo.GetCityByName("MOSCOW")
	if err != nil {
		t.Fatalf("expected no error for case-insensitive match, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
}

func TestGetCityByName_NotFound(t *testing.T) {
	repo := NewMemoryRepo()
	_, err := repo.GetCityByName("Nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent city, got nil")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/geo-service/repository/... -run TestGetCityByName -v`
Expected: FAIL — `repo.GetCityByName undefined`

- [ ] **Step 3: Implement repository GetCityByName**

Add to `services/geo-service/repository/memory.go` after the `GetRegion` method (line 62):

```go
func (r *MemoryRepo) GetCityByName(name string) (*domain.City, error) {
	for _, city := range r.cities {
		if strings.EqualFold(city.Name, name) {
			return &city, nil
		}
	}
	return nil, fmt.Errorf("city with name %q not found", name)
}
```

Add `"strings"` to the import block.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/geo-service/repository/... -run TestGetCityByName -v`
Expected: PASS

- [ ] **Step 5: Write failing test for usecase GetCityByName**

Create `services/geo-service/usecase/geo_test.go`:

```go
package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/geo-service/repository"
)

func TestGetCityByName_Found(t *testing.T) {
	repo := repository.NewMemoryRepo()
	uc := NewGeoUseCase(repo)
	city, err := uc.GetCityByName("Moscow")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
	if city.Lat != 55.7558 {
		t.Errorf("expected latitude 55.7558, got %f", city.Lat)
	}
}

func TestGetCityByName_NotFound(t *testing.T) {
	repo := repository.NewMemoryRepo()
	uc := NewGeoUseCase(repo)
	_, err := uc.GetCityByName("Nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent city, got nil")
	}
}
```

- [ ] **Step 6: Run test to verify it fails**

Run: `go test ./services/geo-service/usecase/... -run TestGetCityByName -v`
Expected: FAIL — `uc.GetCityByName undefined`

- [ ] **Step 7: Implement usecase GetCityByName**

Add to `services/geo-service/usecase/geo.go`:

Add `GetCityByName(name string) (*domain.City, error)` to the `GeoRepository` interface (after `GetRegion`):

```go
type GeoRepository interface {
	GetCity(id string) (*domain.City, error)
	GetRegion(id string) (*domain.Region, error)
	GetCityByName(name string) (*domain.City, error)
}
```

Add method on `GeoUseCase` after `GetRegion` (line 28):

```go
func (uc *GeoUseCase) GetCityByName(name string) (*domain.City, error) {
	return uc.repo.GetCityByName(name)
}
```

- [ ] **Step 8: Run test to verify it passes**

Run: `go test ./services/geo-service/usecase/... -run TestGetCityByName -v`
Expected: PASS

- [ ] **Step 9: Add GetCityByName to handler interface and implement**

In `services/geo-service/handler/grpc.go`, add `GetCityByName(name string) (*domain.City, error)` to the `GeoUseCase` interface (after `GetDistancesBatch`):

```go
type GeoUseCase interface {
	GetCity(id string) (*domain.City, error)
	GetRegion(id string) (*domain.Region, error)
	GetTimezone(cityID string) (string, error)
	GetDistance(cityFromID, cityToID string) (float64, error)
	GetDistancesBatch(pairs []domain.CityPair) ([]float64, error)
	GetCityByName(name string) (*domain.City, error)
}
```

Add handler method after `GetDistancesBatch` (line 88):

```go
func (h *GeoHandler) GetCityByName(_ context.Context, req *geov1.GetCityByNameRequest) (*geov1.GetCityByNameResponse, error) {
	city, err := h.uc.GetCityByName(req.GetName())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "city with name %q not found", req.GetName())
	}
	return &geov1.GetCityByNameResponse{
		CityId:    city.ID,
		Name:      city.Name,
		RegionId:  city.RegionID,
		Latitude:  city.Lat,
		Longitude: city.Lon,
	}, nil
}
```

- [ ] **Step 10: Verify build**

Run: `go build ./services/geo-service/...`
Expected: compiles with no errors

- [ ] **Step 11: Commit**

```bash
git add services/geo-service/ services/geo-service/repository/ services/geo-service/usecase/ services/geo-service/handler/
git commit -m "feat(geo-service): add GetCityByName RPC with case-insensitive lookup"
```

---

### Task 3: task-service — Fail + IncrementReassignment + FailTask

**Files:**
- Modify: `services/task-service/domain/models.go`
- Modify: `services/task-service/usecase/task.go`
- Modify: `services/task-service/repository/memory.go`
- Modify: `services/task-service/handler/grpc.go`
- Test: `services/task-service/domain/models_test.go`
- Test: `services/task-service/usecase/task_test.go`

**Interfaces:**
- Consumes: `taskv1.IncrementReassignmentRequest/Response`, `taskv1.FailTaskRequest/Response` from Task 1
- Produces: `domain.Task.Fail()`, `TaskRepository.IncrementReassignment(taskID string) (*domain.Task, error)`, `TaskRepository.Update(task *domain.Task) error`, `TaskUseCase.IncrementReassignment(taskID string) (int32, error)`, `TaskUseCase.FailTask(taskID string) error`

- [ ] **Step 1: Write failing test for domain Task.Fail()**

Create `services/task-service/domain/models_test.go`:

```go
package domain

import "testing"

func TestTask_Fail_FromOpen(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusOpen}
	if err := task.Fail(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("expected status %q, got %q", TaskStatusFailed, task.Status)
	}
}

func TestTask_Fail_FromAssigned(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusAssigned}
	if err := task.Fail(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("expected status %q, got %q", TaskStatusFailed, task.Status)
	}
}

func TestTask_Fail_FromFailed(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusFailed}
	err := task.Fail()
	if err == nil {
		t.Fatal("expected error when failing already-failed task, got nil")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/task-service/domain/... -run TestTask_Fail -v`
Expected: FAIL — `task.Fail undefined`

- [ ] **Step 3: Implement domain Fail() method**

Add to `services/task-service/domain/models.go` after the `Assign()` method (line 40):

```go
func (t *Task) Fail() error {
	if t.Status == TaskStatusFailed {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusFailed}
	}
	t.Status = TaskStatusFailed
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/task-service/domain/... -run TestTask_Fail -v`
Expected: PASS

- [ ] **Step 5: Write failing test for repository IncrementReassignment**

Create `services/task-service/repository/memory_test.go`:

```go
package repository

import (
	"testing"
)

func TestIncrementReassignment_Success(t *testing.T) {
	repo := NewMemoryTaskRepository()
	task, err := repo.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.ReassignmentCount != 1 {
		t.Errorf("expected reassignment_count=1, got %d", task.ReassignmentCount)
	}
	task, err = repo.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.ReassignmentCount != 2 {
		t.Errorf("expected reassignment_count=2, got %d", task.ReassignmentCount)
	}
}

func TestIncrementReassignment_NotFound(t *testing.T) {
	repo := NewMemoryTaskRepository()
	_, err := repo.IncrementReassignment("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task, got nil")
	}
}

func TestUpdate_Fail(t *testing.T) {
	repo := NewMemoryTaskRepository()
	task, _ := repo.GetByID("task-1")
	task.Status = "failed"
	if err := repo.Update(task); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	updated, _ := repo.GetByID("task-1")
	if updated.Status != "failed" {
		t.Errorf("expected status 'failed', got %q", updated.Status)
	}
}
```

- [ ] **Step 6: Run test to verify it fails**

Run: `go test ./services/task-service/repository/... -v`
Expected: FAIL — `repo.IncrementReassignment undefined`

- [ ] **Step 7: Implement repository IncrementReassignment + Update**

Add to `services/task-service/repository/memory.go` after `MarkPublished` (line 121):

```go
func (r *MemoryTaskRepository) IncrementReassignment(taskID string) (*domain.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	task, ok := r.tasks[taskID]
	if !ok {
		return nil, fmt.Errorf("task %s not found", taskID)
	}
	if task.Status == domain.TaskStatusFailed {
		return nil, fmt.Errorf("task %s is already failed", taskID)
	}
	task.ReassignmentCount++
	copy := *task
	return &copy, nil
}

func (r *MemoryTaskRepository) Update(task *domain.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.tasks[task.ID]
	if !ok {
		return fmt.Errorf("task %s not found", task.ID)
	}
	existing.Status = task.Status
	existing.AssignedWorkerID = task.AssignedWorkerID
	existing.ReassignmentCount = task.ReassignmentCount
	return nil
}
```

- [ ] **Step 8: Run test to verify it passes**

Run: `go test ./services/task-service/repository/... -v`
Expected: PASS

- [ ] **Step 9: Write failing test for usecase IncrementReassignment + FailTask**

Create `services/task-service/usecase/task_test.go`:

```go
package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/repository"
)

func TestIncrementReassignment_Success(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	count, err := uc.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if count != 1 {
		t.Errorf("expected count=1, got %d", count)
	}
}

func TestIncrementReassignment_NotFound(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	_, err := uc.IncrementReassignment("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestFailTask_Success(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	err := uc.FailTask("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	task, _ := uc.GetTask("task-1")
	if task.Status != domain.TaskStatusFailed {
		t.Errorf("expected status %q, got %q", domain.TaskStatusFailed, task.Status)
	}
}

func TestFailTask_NotFound(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	err := uc.FailTask("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestIncrementReassignment_AlreadyFailed(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	_ = uc.FailTask("task-1")
	_, err := uc.IncrementReassignment("task-1")
	if err == nil {
		t.Fatal("expected error when incrementing already-failed task")
	}
}
```

- [ ] **Step 10: Run test to verify it fails**

Run: `go test ./services/task-service/usecase/... -v`
Expected: FAIL — `uc.IncrementReassignment undefined`

- [ ] **Step 11: Implement usecase IncrementReassignment + FailTask**

Add to `services/task-service/usecase/task.go`:

Add `IncrementReassignment(taskID string) (*domain.Task, error)` and `Update(task *domain.Task) error` to the `TaskRepository` interface:

```go
type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	IncrementReassignment(taskID string) (*domain.Task, error)
	Update(task *domain.Task) error
}
```

Add methods after `ListTasks` (line 66):

```go
func (uc *TaskUseCase) IncrementReassignment(taskID string) (int32, error) {
	task, err := uc.repo.IncrementReassignment(taskID)
	if err != nil {
		return 0, err
	}
	log.Printf("incremented reassignment count for task %s to %d", taskID, task.ReassignmentCount)
	return task.ReassignmentCount, nil
}

func (uc *TaskUseCase) FailTask(taskID string) error {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return err
	}
	if err := task.Fail(); err != nil {
		return err
	}
	if err := uc.repo.Update(task); err != nil {
		return err
	}
	log.Printf("task %s marked as failed", taskID)
	return nil
}
```

- [ ] **Step 12: Run test to verify it passes**

Run: `go test ./services/task-service/usecase/... -v`
Expected: PASS

- [ ] **Step 13: Add handler methods for IncrementReassignment + FailTask**

In `services/task-service/handler/grpc.go`, add to `TaskUseCase` interface:

```go
type TaskUseCase interface {
	CreateTask(description, clientID, city string) (string, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks(clientID string) ([]domain.Task, error)
	IncrementReassignment(taskID string) (int32, error)
	FailTask(taskID string) error
}
```

Add handler methods after `ListTasks` (line 54):

```go
func (h *TaskHandler) IncrementReassignment(_ context.Context, req *taskv1.IncrementReassignmentRequest) (*taskv1.IncrementReassignmentResponse, error) {
	count, err := h.uc.IncrementReassignment(req.GetTaskId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "increment reassignment: %v", err)
	}
	return &taskv1.IncrementReassignmentResponse{ReassignmentCount: count}, nil
}

func (h *TaskHandler) FailTask(_ context.Context, req *taskv1.FailTaskRequest) (*taskv1.FailTaskResponse, error) {
	if err := h.uc.FailTask(req.GetTaskId()); err != nil {
		return nil, status.Errorf(codes.Internal, "fail task: %v", err)
	}
	return &taskv1.FailTaskResponse{Success: true}, nil
}
```

- [ ] **Step 14: Verify build**

Run: `go build ./services/task-service/...`
Expected: compiles with no errors

- [ ] **Step 15: Commit**

```bash
git add services/task-service/
git commit -m "feat(task-service): add Fail domain method, IncrementReassignment and FailTask RPCs"
```

---

### Task 4: matching-service Domain Changes

**Files:**
- Modify: `services/matching-service/domain/models.go`
- Modify: `services/matching-service/domain/errors.go`
- Test: `services/matching-service/domain/models_test.go`

**Interfaces:**
- Produces: `MatchCandidate.Distance`, `MatchResult.RejectedWorkers`, `OfferRejectedEvent`, `TaskFailedEvent`, `ErrTaskNotFound`

- [ ] **Step 1: Write failing test for domain changes**

Create `services/matching-service/domain/models_test.go`:

```go
package domain

import (
	"math"
	"testing"
)

func TestMatchCandidate_Distance(t *testing.T) {
	c := MatchCandidate{WorkerID: "w1", Score: 4.5, Distance: 100.0}
	if c.Distance != 100.0 {
		t.Errorf("expected distance 100.0, got %f", c.Distance)
	}
}

func TestMatchResult_RejectedWorkers(t *testing.T) {
	mr := &MatchResult{MatchID: "m1", TaskID: "t1", RejectedWorkers: []string{"w1", "w2"}}
	if len(mr.RejectedWorkers) != 2 {
		t.Errorf("expected 2 rejected workers, got %d", len(mr.RejectedWorkers))
	}
}

func TestMatchResult_IsWorkerRejected(t *testing.T) {
	mr := &MatchResult{MatchID: "m1", TaskID: "t1", RejectedWorkers: []string{"w1", "w2"}}
	if !mr.IsWorkerRejected("w1") {
		t.Error("expected w1 to be rejected")
	}
	if mr.IsWorkerRejected("w3") {
		t.Error("expected w3 to NOT be rejected")
	}
}

func TestMatchResult_AddRejectedWorker(t *testing.T) {
	mr := &MatchResult{MatchID: "m1", TaskID: "t1"}
	mr.AddRejectedWorker("w1")
	if !mr.IsWorkerRejected("w1") {
		t.Error("expected w1 to be rejected after adding")
	}
}

func TestMatchResult_NextCandidate(t *testing.T) {
	mr := &MatchResult{
		MatchID:    "m1",
		TaskID:     "t1",
		Candidates: []MatchCandidate{{WorkerID: "w1"}, {WorkerID: "w2"}, {WorkerID: "w3"}},
		RejectedWorkers: []string{"w1"},
	}
	next := mr.NextCandidate()
	if next == nil {
		t.Fatal("expected next candidate, got nil")
	}
	if next.WorkerID != "w2" {
		t.Errorf("expected next candidate w2, got %q", next.WorkerID)
	}
}

func TestMatchResult_NextCandidate_NoneLeft(t *testing.T) {
	mr := &MatchResult{
		MatchID:    "m1",
		TaskID:     "t1",
		Candidates: []MatchCandidate{{WorkerID: "w1"}},
		RejectedWorkers: []string{"w1"},
	}
	next := mr.NextCandidate()
	if next != nil {
		t.Errorf("expected nil when no candidates left, got %v", next)
	}
}

func TestMatchResult_NextCandidate_EmptyCandidates(t *testing.T) {
	mr := &MatchResult{MatchID: "m1", TaskID: "t1"}
	if mr.NextCandidate() != nil {
		t.Error("expected nil for empty candidates")
	}
	if mr.NextCandidate() != nil && !math.IsInf(0, 0) {
		t.Skip("placeholder")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/matching-service/domain/... -v`
Expected: FAIL — `mr.RejectedWorkers undefined`, `mr.IsWorkerRejected undefined`, etc.

- [ ] **Step 3: Implement domain changes**

In `services/matching-service/domain/models.go`:

Add `Distance` to `MatchCandidate`:

```go
type MatchCandidate struct {
	WorkerID string
	Name     string
	Score    float64
	Distance float64
}
```

Add `RejectedWorkers` to `MatchResult` and new methods:

```go
type MatchResult struct {
	MatchID         string
	TaskID          string
	Candidates      []MatchCandidate
	Status          string
	RejectedWorkers []string
}

func (m *MatchResult) IsWorkerRejected(workerID string) bool {
	for _, w := range m.RejectedWorkers {
		if w == workerID {
			return true
		}
	}
	return false
}

func (m *MatchResult) AddRejectedWorker(workerID string) {
	m.RejectedWorkers = append(m.RejectedWorkers, workerID)
}

func (m *MatchResult) NextCandidate() *MatchCandidate {
	for i := range m.Candidates {
		if !m.IsWorkerRejected(m.Candidates[i].WorkerID) {
			return &m.Candidates[i]
		}
	}
	return nil
}
```

Add `ClientID` to `TaskCreatedEvent` (already exists — no change needed).

Add `ClientID` to `MatchFoundEvent`:

```go
type MatchFoundEvent struct {
	TaskID            string
	WorkerID          string
	WorkerName        string
	ClientID          string
	ReassignmentCount int32
}
```

Add new event types:

```go
type OfferRejectedEvent struct {
	TaskID   string
	WorkerID string
	Reason   string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
```

Add `CityID` to `WorkerInfo`:

```go
type WorkerInfo struct {
	ID      string
	Name    string
	Skills  []string
	CityID  string
}
```

In `services/matching-service/domain/errors.go`, add:

```go
func NewTaskNotFound(id string) error {
	return &ErrNotFound{Entity: "task", ID: id}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/matching-service/domain/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add services/matching-service/domain/
git commit -m "feat(matching-service/domain): add Distance, RejectedWorkers, NextCandidate, new event types"
```

---

### Task 5: matching-service Gateways (geo + task)

**Files:**
- Create: `services/matching-service/gateway/geo.go`
- Create: `services/matching-service/gateway/task.go`
- Test: `services/matching-service/gateway/geo_test.go`
- Test: `services/matching-service/gateway/task_test.go`

**Interfaces:**
- Consumes: `geov1.GeoServiceClient`, `taskv1.TaskServiceClient` from Task 1
- Produces: `GeoGateway` implementing `DistanceProvider`, `TaskGateway` implementing `TaskStateManager`

- [ ] **Step 1: Create geo gateway**

Create `services/matching-service/gateway/geo.go`:

```go
package gateway

import (
	"context"
	"math"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

func (g *GeoGateway) GetCityByName(ctx context.Context, name string) (string, float64, float64, error) {
	resp, err := g.client.GetCityByName(ctx, &geov1.GetCityByNameRequest{Name: name})
	if err != nil {
		return "", 0, 0, err
	}
	return resp.GetCityId(), resp.GetLatitude(), resp.GetLongitude(), nil
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	protoPairs := make([]*geov1.DistancePair, 0, len(pairs))
	for _, p := range pairs {
		protoPairs = append(protoPairs, &geov1.DistancePair{
			CityFrom: p.FromID,
			CityTo:   p.ToID,
		})
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: protoPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
```

- [ ] **Step 2: Create task gateway**

Create `services/matching-service/gateway/task.go`:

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

func (g *TaskGateway) IncrementReassignment(ctx context.Context, taskID string) (int32, error) {
	resp, err := g.client.IncrementReassignment(ctx, &taskv1.IncrementReassignmentRequest{TaskId: taskID})
	if err != nil {
		return 0, err
	}
	return resp.GetReassignmentCount(), nil
}

func (g *TaskGateway) FailTask(ctx context.Context, taskID string) error {
	_, err := g.client.FailTask(ctx, &taskv1.FailTaskRequest{TaskId: taskID})
	return err
}
```

- [ ] **Step 3: Verify build**

Run: `go build ./services/matching-service/gateway/...`
Expected: compiles with no errors

- [ ] **Step 4: Commit**

```bash
git add services/matching-service/gateway/
git commit -m "feat(matching-service/gateway): add GeoGateway and TaskGateway"
```

---

### Task 6: matching-service Repository Changes

**Files:**
- Modify: `services/matching-service/repository/memory.go`
- Test: `services/matching-service/repository/memory_test.go`

**Interfaces:**
- Consumes: `domain.MatchResult.RejectedWorkers`, `domain.MatchResult.AddRejectedWorker` from Task 4
- Produces: `MatchRepository.GetByTaskID(taskID string) (*domain.MatchResult, error)`, `MatchRepository.AddRejectedWorker(matchID, workerID string) bool`, `MatchRepository.AddEvent(payload []byte, subject string)`

- [ ] **Step 1: Write failing test for repository new methods**

Create `services/matching-service/repository/memory_test.go`:

```go
package repository

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

func TestGetByTaskID_Found(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-100")
	candidates := []domain.MatchCandidate{{WorkerID: "w1", Score: 4.5}}
	repo.CompleteWithEvent(matchID, candidates, []byte("{}"), "match.found")

	result, err := repo.GetByTaskID("task-100")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.TaskID != "task-100" {
		t.Errorf("expected task_id 'task-100', got %q", result.TaskID)
	}
}

func TestGetByTaskID_NotFound(t *testing.T) {
	repo := NewMemoryMatchRepository()
	_, err := repo.GetByTaskID("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestAddRejectedWorker_New(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-200")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{{WorkerID: "w1"}}, []byte("{}"), "match.found")

	added := repo.AddRejectedWorker(matchID, "w1")
	if !added {
		t.Error("expected worker to be added (first time)")
	}
}

func TestAddRejectedWorker_Duplicate(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-300")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{{WorkerID: "w1"}}, []byte("{}"), "match.found")

	repo.AddRejectedWorker(matchID, "w1")
	added := repo.AddRejectedWorker(matchID, "w1")
	if added {
		t.Error("expected worker to NOT be added (duplicate)")
	}
}

func TestAddEvent(t *testing.T) {
	repo := NewMemoryMatchRepository()
	repo.AddEvent([]byte("payload"), "task.failed")
	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Subject != "task.failed" {
		t.Errorf("expected subject 'task.failed', got %q", events[0].Subject)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/matching-service/repository/... -v`
Expected: FAIL — `repo.GetByTaskID undefined`, `repo.AddRejectedWorker undefined`, `repo.AddEvent undefined`

- [ ] **Step 3: Implement repository methods**

Add to `services/matching-service/repository/memory.go` after `MarkPublished` (line 113):

```go
func (r *MemoryMatchRepository) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, result := range r.results {
		if result.TaskID == taskID {
			copy := *result
			copy.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
			copy.RejectedWorkers = append([]string(nil), result.RejectedWorkers...)
			return &copy, nil
		}
	}
	return nil, domain.NewTaskNotFound(taskID)
}

func (r *MemoryMatchRepository) AddRejectedWorker(matchID, workerID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	result, ok := r.results[matchID]
	if !ok {
		return false
	}
	for _, w := range result.RejectedWorkers {
		if w == workerID {
			return false
		}
	}
	result.RejectedWorkers = append(result.RejectedWorkers, workerID)
	return true
}

func (r *MemoryMatchRepository) AddEvent(payload []byte, subject string) {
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

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/matching-service/repository/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add services/matching-service/repository/
git commit -m "feat(matching-service/repository): add GetByTaskID, AddRejectedWorker, AddEvent"
```

---

### Task 7: matching-service Usecase — Distance Tie-Breaker in ProcessTaskCreated

**Files:**
- Modify: `services/matching-service/usecase/matching.go`
- Modify: `services/matching-service/gateway/worker_facade.go`
- Test: `services/matching-service/usecase/matching_test.go`

**Interfaces:**
- Consumes: `GeoGateway` from Task 5, `MatchCandidate.Distance` from Task 4, `WorkerInfo.CityID` from Task 4
- Produces: `DistanceProvider` interface, updated `MatchingUseCase` with geo field, updated `match.found` payload with `client_id`

- [ ] **Step 1: Update WorkerFacadeGateway to pass CityID**

In `services/matching-service/gateway/worker_facade.go`, update the `SearchBySkills` method to include `CityID`:

```go
func (g *WorkerFacadeGateway) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	resp, err := g.client.SearchBySkills(ctx, &workerfacadev1.SearchBySkillsRequest{
		Skills: skills,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, err
	}
	workers := make([]domain.WorkerInfo, 0, len(resp.GetWorkers()))
	for _, w := range resp.GetWorkers() {
		workers = append(workers, domain.WorkerInfo{
			ID:     w.GetId(),
			Name:   w.GetName(),
			Skills: w.GetSkills(),
			CityID: w.GetCityId(),
		})
	}
	return workers, nil
}
```

- [ ] **Step 2: Add DistanceProvider interface and update MatchingUseCase struct**

In `services/matching-service/usecase/matching.go`, add interface and update struct:

```go
type DistanceProvider interface {
	GetCityByName(ctx context.Context, name string) (cityID string, lat, lon float64, err error)
	GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error)
}
```

Update `MatchingUseCase` struct:

```go
type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      DistanceProvider
}
```

Update `NewMatchingUseCase`:

```go
func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, geo DistanceProvider) *MatchingUseCase {
	return &MatchingUseCase{
		repo:     repo,
		analyzer: analyzer,
		searcher: searcher,
		ratings:  ratings,
		geo:      geo,
	}
}
```

Update `MatchRepository` interface to include new methods:

```go
type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool
	GetByID(id string) (*domain.MatchResult, error)
	GetByTaskID(taskID string) (*domain.MatchResult, error)
	AddRejectedWorker(matchID, workerID string) bool
	AddEvent(payload []byte, subject string)
}
```

- [ ] **Step 3: Update ProcessTaskCreated with distance tie-breaker and client_id**

Replace the body of `ProcessTaskCreated` in `services/matching-service/usecase/matching.go` (lines 53-144) with:

```go
func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, clientID string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if alreadyCompleted {
		log.Printf("task %s already matched (match_id=%s), skipping", taskID, matchID)
		return
	}

	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		log.Printf("failed to analyze text for task %s: %v", taskID, err)
		return
	}
	log.Printf("task %s requirements: %v, level: %s, category: %s, urgent: %v",
		taskID, analysis.Requirements, analysis.Level, analysis.Category, analysis.Urgency)

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		log.Printf("failed to search workers for task %s: %v", taskID, err)
		return
	}
	if len(workers) == 0 {
		log.Printf("no workers found for task %s", taskID)
		return
	}
	log.Printf("found %d candidate workers for task %s", len(workers), taskID)

	type ratedCandidate struct {
		workerID string
		name     string
		rating   float64
		distance float64
	}

	taskCityID, _, _, geoErr := uc.geo.GetCityByName(ctx, city)
	if geoErr != nil {
		log.Printf("failed to resolve city %q for task %s: %v (skipping distance tie-breaker)", city, taskID, geoErr)
		taskCityID = ""
	}

	var distancePairs []domain.CityPair
	var distanceIndices []int
	for i, w := range workers {
		if w.CityID == "" || taskCityID == "" {
			continue
		}
		distancePairs = append(distancePairs, domain.CityPair{FromID: taskCityID, ToID: w.CityID})
		distanceIndices = append(distanceIndices, i)
	}

	distances := make([]float64, len(workers))
	for i := range distances {
		distances[i] = math.MaxFloat64
	}
	if len(distancePairs) > 0 {
		batchDistances, err := uc.geo.GetDistancesBatch(ctx, distancePairs)
		if err != nil {
			log.Printf("failed to get distances batch for task %s: %v (using max distances)", taskID, err)
		} else {
			for i, idx := range distanceIndices {
				distances[idx] = batchDistances[i]
			}
		}
	}

	var candidates []ratedCandidate
	for i, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, ratedCandidate{
			workerID: w.ID,
			name:     w.Name,
			rating:   rating,
			distance: distances[i],
		})
	}

	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return candidates[i].distance < candidates[j].distance
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f, distance %.2f km",
		taskID, best.workerID, best.name, best.rating, best.distance)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
			Distance: c.distance,
		}
	}

	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		WorkerID          string `json:"worker_id"`
		WorkerName        string `json:"worker_name"`
		MatchID           string `json:"match_id"`
		ClientID          string `json:"client_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
	}{
		TaskID:            taskID,
		WorkerID:          best.workerID,
		WorkerName:        best.name,
		MatchID:           matchID,
		ClientID:          clientID,
		ReassignmentCount: 0,
	})
	if err != nil {
		log.Printf("failed to marshal match.found: %v", err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, natsSubjectMatchFound) {
		log.Printf("task %s: match %s already completed by another handler, skipping", taskID, matchID)
		return
	}
	log.Printf("completed match %s for task %s", matchID, taskID)
}
```

Add `"math"` to the import block.

Update `FindMatch` to pass empty `clientID`:

```go
func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city, "")
	}
	return matchID
}
```

- [ ] **Step 4: Update subscriber to pass clientID**

In `services/matching-service/infra/subscriber.go`, update `TaskCreatedHandler` interface:

```go
type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, city, clientID string)
}
```

Update the subscription callback:

```go
func (s *NATSSubscriber) SubscribeTaskCreated(handler TaskCreatedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskCreated, func(msg *nats.Msg) {
		var payload natsTaskCreatedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.created: %v", err)
			return
		}
		handler.ProcessTaskCreated(payload.TaskID, payload.Description, payload.City, payload.ClientID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskCreated)
	return nil
}
```

- [ ] **Step 5: Verify build (will fail on main.go until Task 9)**

Run: `go build ./services/matching-service/usecase/...`
Expected: may fail due to `NewMatchingUseCase` signature change — this will be fixed in Task 9 when we update main.go

- [ ] **Step 6: Commit**

```bash
git add services/matching-service/usecase/ services/matching-service/gateway/ services/matching-service/infra/subscriber.go
git commit -m "feat(matching-service/usecase): add distance tie-breaker ranking and client_id in match.found payload"
```

---

### Task 8: matching-service Usecase — ProcessOfferRejection

**Files:**
- Modify: `services/matching-service/usecase/matching.go`
- Test: `services/matching-service/usecase/matching_test.go`

**Interfaces:**
- Consumes: `TaskGateway` from Task 5, `MatchRepository.GetByTaskID/AddRejectedWorker/AddEvent` from Task 6
- Produces: `TaskStateManager` interface, `MatchingUseCase.ProcessOfferRejection(taskID, workerID string)`

- [ ] **Step 1: Write failing test for ProcessOfferRejection**

Create `services/matching-service/usecase/matching_test.go`:

```go
package usecase

import (
	"context"
	"math"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type mockRepo struct {
	results    map[string]*domain.MatchResult
	rejected   map[string][]string
	events     []mockEvent
}

type mockEvent struct {
	subject string
	payload []byte
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		results:  make(map[string]*domain.MatchResult),
		rejected: make(map[string][]string),
	}
}

func (m *mockRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	for _, r := range m.results {
		if r.TaskID == taskID {
			return r.MatchID, r.Status == domain.MatchStatusCompleted
		}
	}
	matchID := "match-" + taskID
	m.results[matchID] = &domain.MatchResult{MatchID: matchID, TaskID: taskID, Status: domain.MatchStatusPending}
	return matchID, false
}

func (m *mockRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	r, ok := m.results[matchID]
	if !ok || r.Status == domain.MatchStatusCompleted {
		return false
	}
	r.Candidates = append([]domain.MatchCandidate(nil), candidates...)
	r.Status = domain.MatchStatusCompleted
	m.events = append(m.events, mockEvent{subject: subject, payload: payload})
	return true
}

func (m *mockRepo) GetByID(id string) (*domain.MatchResult, error) {
	r, ok := m.results[id]
	if !ok {
		return nil, domain.NewMatchNotFound(id)
	}
	copy := *r
	return &copy, nil
}

func (m *mockRepo) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	for _, r := range m.results {
		if r.TaskID == taskID {
			copy := *r
			copy.Candidates = append([]domain.MatchCandidate(nil), r.Candidates...)
			copy.RejectedWorkers = append([]string(nil), r.RejectedWorkers...)
			return &copy, nil
		}
	}
	return nil, domain.NewTaskNotFound(taskID)
}

func (m *mockRepo) AddRejectedWorker(matchID, workerID string) bool {
	r, ok := m.results[matchID]
	if !ok {
		return false
	}
	for _, w := range r.RejectedWorkers {
		if w == workerID {
			return false
		}
	}
	r.RejectedWorkers = append(r.RejectedWorkers, workerID)
	return true
}

func (m *mockRepo) AddEvent(payload []byte, subject string) {
	m.events = append(m.events, mockEvent{subject: subject, payload: payload})
}

func (m *mockRepo) PollEvents() []domain.OutboxEvent {
	return nil
}

func (m *mockRepo) MarkPublished(eventID string) {}

type mockAnalyzer struct{}

func (m *mockAnalyzer) AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"Go"}}, nil
}

type mockSearcher struct{}

func (m *mockSearcher) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	return []domain.WorkerInfo{
		{ID: "w1", Name: "Worker 1", CityID: "moscow"},
		{ID: "w2", Name: "Worker 2", CityID: "spb"},
		{ID: "w3", Name: "Worker 3", CityID: "kazan"},
	}, nil
}

type mockRatings struct{}

func (m *mockRatings) GetAverageRating(ctx context.Context, workerID string) (float64, error) {
	return 4.5, nil
}

type mockGeo struct{}

func (m *mockGeo) GetCityByName(ctx context.Context, name string) (string, float64, float64, error) {
	return "moscow", 55.7558, 37.6173, nil
}

func (m *mockGeo) GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	result := make([]float64, len(pairs))
	for i := range pairs {
		result[i] = 100.0 * float64(i+1)
	}
	return result, nil
}

type mockTaskManager struct {
	counts map[string]int32
	failed map[string]bool
}

func newMockTaskManager() *mockTaskManager {
	return &mockTaskManager{counts: make(map[string]int32), failed: make(map[string]bool)}
}

func (m *mockTaskManager) IncrementReassignment(ctx context.Context, taskID string) (int32, error) {
	m.counts[taskID]++
	return m.counts[taskID], nil
}

func (m *mockTaskManager) FailTask(ctx context.Context, taskID string) error {
	m.failed[taskID] = true
	return nil
}

func setupTestUsecase(t *testing.T) (*MatchingUseCase, *mockRepo, *mockTaskManager) {
	repo := newMockRepo()
	tm := newMockTaskManager()
	uc := NewMatchingUseCase(repo, &mockAnalyzer{}, &mockSearcher{}, &mockRatings{}, &mockGeo{})
	uc.taskMgr = tm
	uc.clientIDForTask = map[string]string{"task-reassign": "client-1"}
	return uc, repo, tm
}

func TestProcessOfferRejection_ReassignToNext(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")

	if len(tm.counts) != 1 || tm.counts["task-reassign"] != 1 {
		t.Errorf("expected reassignment count=1, got %v", tm.counts)
	}
	if tm.failed["task-reassign"] {
		t.Error("task should not be failed after first rejection")
	}
}

func TestProcessOfferRejection_ThreeRejectionsFailTask(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w2")
	uc.ProcessOfferRejection("task-reassign", "w3")

	if !tm.failed["task-reassign"] {
		t.Error("task should be failed after 3 rejections")
	}
}

func TestProcessOfferRejection_Idempotent(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w1")

	if tm.counts["task-reassign"] != 1 {
		t.Errorf("expected count=1 (idempotent), got %d", tm.counts["task-reassign"])
	}
}

func TestProcessOfferRejection_NoCandidatesLeft(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w2")
	uc.ProcessOfferRejection("task-reassign", "w3")

	if !tm.failed["task-reassign"] {
		t.Error("task should be failed when all candidates rejected")
	}
}

func TestProcessOfferRejection_MatchNotFound(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessOfferRejection("nonexistent", "w1")

	if len(tm.counts) != 0 {
		t.Errorf("expected no increments for nonexistent task, got %v", tm.counts)
	}
}

func TestProcessTaskCreated_DistanceTieBreaker(t *testing.T) {
	uc, repo, _ := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-dist", "need Go developer", "Moscow", "client-1")

	result, err := repo.GetByTaskID("task-dist")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d", len(result.Candidates))
	}
	for _, c := range result.Candidates {
		if c.Distance == math.MaxFloat64 {
			t.Errorf("expected distance to be set for worker %s, got MaxFloat64", c.WorkerID)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/matching-service/usecase/... -v`
Expected: FAIL — `uc.ProcessOfferRejection undefined`, `uc.taskMgr undefined`, `uc.clientIDForTask undefined`

- [ ] **Step 3: Implement ProcessOfferRejection**

Add interface to `services/matching-service/usecase/matching.go`:

```go
type TaskStateManager interface {
	IncrementReassignment(ctx context.Context, taskID string) (int32, error)
	FailTask(ctx context.Context, taskID string) error
}
```

Add new NATS subject constant:

```go
const natsSubjectTaskFailed = "task.failed"
```

Add fields to `MatchingUseCase` struct:

```go
type MatchingUseCase struct {
	repo            MatchRepository
	analyzer        SkillAnalyzer
	searcher        WorkerSearcher
	ratings         RatingProvider
	geo             DistanceProvider
	taskMgr         TaskStateManager
	clientIDForTask map[string]string
}
```

Add method after `ProcessTaskCreated`:

```go
func (uc *MatchingUseCase) ProcessOfferRejection(taskID, workerID string) {
	ctx := context.Background()

	log.Printf("processing offer.rejected: task_id=%s, worker_id=%s", taskID, workerID)

	result, err := uc.repo.GetByTaskID(taskID)
	if err != nil {
		log.Printf("offer.rejected: match not found for task %s: %v", taskID, err)
		return
	}

	if !uc.repo.AddRejectedWorker(result.MatchID, workerID) {
		log.Printf("offer.rejected: worker %s already rejected for task %s, skipping (idempotent)", workerID, taskID)
		return
	}

	clientID := uc.clientIDForTask[taskID]

	count, err := uc.taskMgr.IncrementReassignment(ctx, taskID)
	if err != nil {
		log.Printf("offer.rejected: failed to increment reassignment for task %s: %v", taskID, err)
		return
	}

	next := result.NextCandidate()
	if next == nil || count > maxReassignments {
		uc.failTask(taskID, clientID)
		return
	}

	log.Printf("reassigning task %s to worker %s (%s), reassignment_count=%d", taskID, next.WorkerID, next.Name, count)

	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		WorkerID          string `json:"worker_id"`
		WorkerName        string `json:"worker_name"`
		MatchID           string `json:"match_id"`
		ClientID          string `json:"client_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
	}{
		TaskID:            taskID,
		WorkerID:          next.WorkerID,
		WorkerName:        next.Name,
		MatchID:           result.MatchID,
		ClientID:          clientID,
		ReassignmentCount: count,
	})
	if err != nil {
		log.Printf("offer.rejected: failed to marshal match.found: %v", err)
		return
	}

	uc.repo.AddEvent(payload, natsSubjectMatchFound)
	log.Printf("published reassignment match.found for task %s to worker %s", taskID, next.WorkerID)
}

func (uc *MatchingUseCase) failTask(taskID, clientID string) {
	ctx := context.Background()

	log.Printf("failing task %s: all reassignments exhausted", taskID)

	if err := uc.taskMgr.FailTask(ctx, taskID); err != nil {
		log.Printf("failed to fail task %s: %v", taskID, err)
		return
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   taskID,
		ClientID: clientID,
		Reason:   "all_reassignments_exhausted",
	})
	if err != nil {
		log.Printf("failed to marshal task.failed: %v", err)
		return
	}

	uc.repo.AddEvent(payload, natsSubjectTaskFailed)
	log.Printf("published task.failed for task %s", taskID)
}
```

Add constant:

```go
const maxReassignments = 2
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/matching-service/usecase/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add services/matching-service/usecase/
git commit -m "feat(matching-service/usecase): add ProcessOfferRejection with reassignment logic"
```

---

### Task 9: matching-service Infra + main.go Wiring

**Files:**
- Modify: `services/matching-service/infra/subscriber.go`
- Modify: `services/matching-service/main.go`

**Interfaces:**
- Consumes: `MatchingUseCase.ProcessOfferRejection` from Task 8, `GeoGateway` + `TaskGateway` from Task 5

- [ ] **Step 1: Add offer.rejected subscriber**

In `services/matching-service/infra/subscriber.go`, add:

```go
const natsSubjectOfferRejected = "offer.rejected"

type natsOfferRejectedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
	Reason   string `json:"reason"`
}

type OfferRejectedHandler interface {
	ProcessOfferRejection(taskID, workerID string)
}
```

Add subscription method:

```go
func (s *NATSSubscriber) SubscribeOfferRejected(handler OfferRejectedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferRejected, func(msg *nats.Msg) {
		var payload natsOfferRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.rejected: %v", err)
			return
		}
		handler.ProcessOfferRejection(payload.TaskID, payload.WorkerID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferRejected)
	return nil
}
```

- [ ] **Step 2: Update main.go to wire geo gateway, task gateway, and new subscriber**

In `services/matching-service/main.go`, add imports:

```go
geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
```

Add constants:

```go
defaultGeoServiceAddr = "localhost:50060"
defaultTaskServiceAddr = "localhost:50052"
```

Add env reading:

```go
geoServiceAddr := getEnvOrDefault("GEO_SERVICE_ADDR", defaultGeoServiceAddr)
taskServiceAddr := getEnvOrDefault("TASK_SERVICE_ADDR", defaultTaskServiceAddr)
```

Add gRPC connections after reviewConn:

```go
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
```

Add gateways:

```go
geoGW := gateway.NewGeoGateway(geov1.NewGeoServiceClient(geoConn))
taskGW := gateway.NewTaskGateway(taskv1.NewTaskServiceClient(taskConn))
```

Update usecase construction:

```go
uc := usecase.NewMatchingUseCase(repo, analyzerGW, searcherGW, ratingsGW, geoGW)
uc.SetTaskStateManager(taskGW)
```

Add offer.rejected subscription after task.created subscription:

```go
if err := subscriber.SubscribeOfferRejected(uc); err != nil {
	log.Printf("WARNING: failed to subscribe to offer.rejected: %v", err)
}
```

- [ ] **Step 3: Add SetTaskStateManager method to usecase**

In `services/matching-service/usecase/matching.go`, add:

```go
func (uc *MatchingUseCase) SetTaskStateManager(tm TaskStateManager) {
	uc.taskMgr = tm
}
```

Also add a `SetClientID` helper for testing or internal use:

```go
func (uc *MatchingUseCase) SetClientIDForTask(taskID, clientID string) {
	if uc.clientIDForTask == nil {
		uc.clientIDForTask = make(map[string]string)
	}
	uc.clientIDForTask[taskID] = clientID
}
```

And update `ProcessTaskCreated` to store clientID:

After the line `log.Printf("processing task.created: task_id=%s", taskID)` add:

```go
uc.SetClientIDForTask(taskID, clientID)
```

- [ ] **Step 4: Verify build**

Run: `go build ./services/matching-service/...`
Expected: compiles with no errors

- [ ] **Step 5: Run all matching-service tests**

Run: `go test ./services/matching-service/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add services/matching-service/
git commit -m "feat(matching-service): wire geo+task gateways, subscribe to offer.rejected"
```

---

### Task 10: notification-service Domain + Repository

**Files:**
- Modify: `services/notification-service/domain/models.go`
- Modify: `services/notification-service/repository/memory.go`
- Test: `services/notification-service/repository/memory_test.go`

**Interfaces:**
- Produces: `domain.OfferRejectedEvent`, `domain.TaskFailedEvent`, updated `domain.MatchFoundEvent` with `ClientID` + `ReassignmentCount`, `RejectionDedupStore`

- [ ] **Step 1: Update domain models**

In `services/notification-service/domain/models.go`, replace the entire file:

```go
package domain

type MatchFoundEvent struct {
	TaskID            string
	WorkerID          string
	WorkerName        string
	MatchID           string
	ClientID          string
	ReassignmentCount int32
}

type OfferRejectedEvent struct {
	TaskID   string
	WorkerID string
	Reason   string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
```

- [ ] **Step 2: Write failing test for rejection dedup**

Create `services/notification-service/repository/memory_test.go`:

```go
package repository

import "testing"

func TestMarkRejectionProcessed_New(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	if !repo.MarkRejectionProcessed("w1", "task-1") {
		t.Error("expected first rejection to be processed (true)")
	}
}

func TestMarkRejectionProcessed_Duplicate(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	repo.MarkRejectionProcessed("w1", "task-1")
	if repo.MarkRejectionProcessed("w1", "task-1") {
		t.Error("expected duplicate rejection to NOT be processed (false)")
	}
}

func TestMarkRejectionProcessed_DifferentTask(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	repo.MarkRejectionProcessed("w1", "task-1")
	if !repo.MarkRejectionProcessed("w1", "task-2") {
		t.Error("expected same worker different task to be processed (true)")
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./services/notification-service/repository/... -v`
Expected: FAIL — `repo.MarkRejectionProcessed undefined`

- [ ] **Step 4: Implement rejection dedup in repository**

In `services/notification-service/repository/memory.go`, add field and method:

Add `rejections` field to struct:

```go
type MemoryNotificationRepository struct {
	mu         sync.Mutex
	seq        int
	processed  map[string]bool
	rejections map[string]bool
}
```

Update `NewMemoryNotificationRepository`:

```go
func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{
		processed:  make(map[string]bool),
		rejections: make(map[string]bool),
	}
}
```

Add method after `MarkProcessed`:

```go
func (r *MemoryNotificationRepository) MarkRejectionProcessed(workerID, taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := workerID + ":" + taskID
	if r.rejections[key] {
		return false
	}
	r.rejections[key] = true
	return true
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `go test ./services/notification-service/repository/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add services/notification-service/domain/ services/notification-service/repository/
git commit -m "feat(notification-service): add rejection dedup and new event types"
```

---

### Task 11: notification-service Usecase

**Files:**
- Modify: `services/notification-service/usecase/notification.go`
- Test: `services/notification-service/usecase/notification_test.go`

**Interfaces:**
- Consumes: `domain.OfferRejectedEvent`, `domain.TaskFailedEvent`, updated `domain.MatchFoundEvent` from Task 10
- Produces: `NATSPublisher` interface, `RejectionDedupStore` interface, `RejectOffer(workerID, taskID, reason string) (string, bool)`, `HandleTaskFailed(event domain.TaskFailedEvent)`, updated `HandleMatchFound`

- [ ] **Step 1: Write failing test for usecase**

Create `services/notification-service/usecase/notification_test.go`:

```go
package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/repository"
)

type mockPublisher struct {
	published []mockPub
}

type mockPub struct {
	subject string
	payload []byte
}

func (m *mockPublisher) Publish(subject string, payload []byte) error {
	m.published = append(m.published, mockPub{subject: subject, payload: payload})
	return nil
}

func TestRejectOffer_PublishesEvent(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	accepted := uc.RejectOffer("w1", "task-1", "too busy")
	if !accepted {
		t.Error("expected accepted=true")
	}
	if len(pub.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.published))
	}
	if pub.published[0].subject != "offer.rejected" {
		t.Errorf("expected subject 'offer.rejected', got %q", pub.published[0].subject)
	}
}

func TestRejectOffer_DuplicateNotPublished(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.RejectOffer("w1", "task-1", "too busy")
	uc.RejectOffer("w1", "task-1", "too busy")

	if len(pub.published) != 1 {
		t.Errorf("expected 1 published event (dedup), got %d", len(pub.published))
	}
}

func TestHandleMatchFound_ReassignmentSendsClientNotification(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.HandleMatchFound(domain.MatchFoundEvent{
		TaskID:            "task-1",
		WorkerID:          "w2",
		WorkerName:        "Worker 2",
		MatchID:           "match-reassign-1",
		ClientID:          "client-1",
		ReassignmentCount: 1,
	})
}

func TestHandleTaskFailed_SendsNotification(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.HandleTaskFailed(domain.TaskFailedEvent{
		TaskID:   "task-1",
		ClientID: "client-1",
		Reason:   "all_reassignments_exhausted",
	})
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./services/notification-service/usecase/... -v`
Expected: FAIL — `uc.RejectOffer undefined`, `uc.HandleTaskFailed undefined`, `NewNotificationUseCase` signature mismatch

- [ ] **Step 3: Implement usecase changes**

Replace `services/notification-service/usecase/notification.go`:

```go
package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const (
	natsSubjectOfferRejected = "offer.rejected"
)

type IDGenerator interface {
	NextID() string
}

type DedupStore interface {
	MarkProcessed(dedupKey string) bool
}

type RejectionDedupStore interface {
	MarkRejectionProcessed(workerID, taskID string) bool
}

type NATSPublisher interface {
	Publish(subject string, payload []byte) error
}

type NotificationUseCase struct {
	ids    IDGenerator
	dedup  DedupStore
	rejDedup RejectionDedupStore
	pub    NATSPublisher
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore, pub NATSPublisher) *NotificationUseCase {
	rejDedup, _ := dedup.(RejectionDedupStore)
	return &NotificationUseCase{ids: ids, dedup: dedup, rejDedup: rejDedup, pub: pub}
}

func (uc *NotificationUseCase) SendOffer(workerID, taskID, message string) (string, bool) {
	notifID := uc.ids.NextID()
	log.Printf("SendOffer: sending offer to worker %s for task %s (message: %s)", workerID, taskID, message)
	return notifID, true
}

func (uc *NotificationUseCase) SendNotification(notifType, recipientID, title string) (string, bool) {
	notifID := uc.ids.NextID()
	log.Printf("SendNotification: type=%s, recipient=%s, title=%s", notifType, recipientID, title)
	return notifID, true
}

func (uc *NotificationUseCase) HandleMatchFound(event domain.MatchFoundEvent) {
	dedupKey := event.MatchID
	if dedupKey == "" {
		dedupKey = event.TaskID
	}

	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate match.found for %s, skipping", dedupKey)
		return
	}

	if event.ReassignmentCount > 0 && event.ClientID != "" {
		uc.SendNotification("reassignment", event.ClientID,
			"Task reassigned: worker declined, offering to next freelancer")
		log.Printf("sent reassignment notification to client %s for task %s", event.ClientID, event.TaskID)
	}

	log.Printf("Sending offer to worker %s for task %s", event.WorkerID, event.TaskID)
}

func (uc *NotificationUseCase) RejectOffer(workerID, taskID, reason string) bool {
	if uc.rejDedup != nil && !uc.rejDedup.MarkRejectionProcessed(workerID, taskID) {
		log.Printf("duplicate rejection for worker %s task %s, skipping", workerID, taskID)
		return true
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   taskID,
		WorkerID: workerID,
		Reason:   reason,
	})
	if err != nil {
		log.Printf("failed to marshal offer.rejected: %v", err)
		return false
	}

	if uc.pub != nil {
		if err := uc.pub.Publish(natsSubjectOfferRejected, payload); err != nil {
			log.Printf("failed to publish offer.rejected: %v", err)
			return false
		}
	}

	log.Printf("published offer.rejected for task %s worker %s", taskID, workerID)
	return true
}

func (uc *NotificationUseCase) HandleTaskFailed(event domain.TaskFailedEvent) {
	if event.ClientID != "" {
		uc.SendNotification("task_failed", event.ClientID,
			"All available workers have declined your task. The task has been marked as failed.")
		log.Printf("sent task_failed notification to client %s for task %s", event.ClientID, event.TaskID)
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./services/notification-service/usecase/... -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add services/notification-service/usecase/
git commit -m "feat(notification-service/usecase): add RejectOffer, HandleTaskFailed, reassignment client notifications"
```

---

### Task 12: notification-service Handler + Infra + main.go

**Files:**
- Modify: `services/notification-service/handler/grpc.go`
- Modify: `services/notification-service/infra/subscriber.go`
- Modify: `services/notification-service/main.go`

**Interfaces:**
- Consumes: `notificationv1.RejectOfferRequest/Response` from Task 1, `NotificationUseCase.RejectOffer` from Task 11

- [ ] **Step 1: Add RejectOffer to handler**

In `services/notification-service/handler/grpc.go`, add `RejectOffer` to the `NotificationUseCase` interface:

```go
type NotificationUseCase interface {
	SendOffer(workerID, taskID, message string) (string, bool)
	SendNotification(notifType, recipientID, title string) (string, bool)
	RejectOffer(workerID, taskID, reason string) bool
}
```

Add handler method after `SendNotification`:

```go
func (h *NotificationHandler) RejectOffer(_ context.Context, req *notificationv1.RejectOfferRequest) (*notificationv1.RejectOfferResponse, error) {
	accepted := h.uc.RejectOffer(req.GetWorkerId(), req.GetTaskId(), req.GetReason())
	return &notificationv1.RejectOfferResponse{Accepted: accepted}, nil
}
```

- [ ] **Step 2: Update infra subscriber for task.failed and updated match.found**

In `services/notification-service/infra/subscriber.go`, update `natsMatchFoundPayload` to include new fields:

```go
type natsMatchFoundPayload struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	WorkerName        string `json:"worker_name"`
	MatchID           string `json:"match_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}
```

Update `SubscribeMatchFound` callback to pass new fields:

```go
func (s *NATSSubscriber) SubscribeMatchFound(handler MatchFoundHandler) error {
	_, err := s.nc.Subscribe(natsSubjectMatchFound, func(msg *nats.Msg) {
		var payload natsMatchFoundPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.found: %v", err)
			return
		}
		handler.HandleMatchFound(domain.MatchFoundEvent{
			TaskID:            payload.TaskID,
			WorkerID:          payload.WorkerID,
			WorkerName:        payload.WorkerName,
			MatchID:           payload.MatchID,
			ClientID:          payload.ClientID,
			ReassignmentCount: payload.ReassignmentCount,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFound)
	return nil
}
```

Add `task.failed` subscription:

```go
const natsSubjectTaskFailed = "task.failed"

type natsTaskFailedPayload struct {
	TaskID   string `json:"task_id"`
	ClientID string `json:"client_id"`
	Reason   string `json:"reason"`
}

type TaskFailedHandler interface {
	HandleTaskFailed(event domain.TaskFailedEvent)
}
```

Add method:

```go
func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload natsTaskFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		handler.HandleTaskFailed(domain.TaskFailedEvent{
			TaskID:   payload.TaskID,
			ClientID: payload.ClientID,
			Reason:   payload.Reason,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
```

- [ ] **Step 3: Update main.go to wire NATS publisher and task.failed subscriber**

In `services/notification-service/main.go`, add a NATS publisher adapter and wire everything:

Add `NATSPublisher` adapter struct in `main.go`:

```go
type natsPublisher struct {
	nc *nats.Conn
}

func (p *natsPublisher) Publish(subject string, payload []byte) error {
	return p.nc.Publish(subject, payload)
}
```

Update `main()` — replace the repo/uc construction:

```go
	repo := repository.NewMemoryNotificationRepository()

	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()
	}

	var pub usecase.NATSPublisher
	if nc != nil {
		pub = &natsPublisher{nc: nc}
	}

	uc := usecase.NewNotificationUseCase(repo, repo, pub)
```

Update the subscriber section to also subscribe to `task.failed`:

```go
	if nc != nil {
		subscriber := infra.NewNATSSubscriber(nc)
		if err := subscriber.SubscribeMatchFound(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to match.found: %v", err)
		}
		if err := subscriber.SubscribeTaskFailed(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to task.failed: %v", err)
		}
	}
```

- [ ] **Step 4: Verify build**

Run: `go build ./services/notification-service/...`
Expected: compiles with no errors

- [ ] **Step 5: Run all notification-service tests**

Run: `go test ./services/notification-service/... -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add services/notification-service/
git commit -m "feat(notification-service): add RejectOffer RPC, task.failed subscription, NATS publishing"
```

---

### Task 13: Final Build + Test All Services

- [ ] **Step 1: Build all services**

Run: `go build ./...`
Expected: compiles with no errors

- [ ] **Step 2: Run all tests**

Run: `go test ./... -v`
Expected: all tests PASS

- [ ] **Step 3: Run vet**

Run: `go vet ./...`
Expected: no issues

- [ ] **Step 4: Final commit if any remaining changes**

```bash
git add -A
git commit -m "feat: smart task reassignment — complete implementation"
```
