## Context

See `proposal.md` for motivation. The freelance-marketplace codebase is a Go microservices monorepo using Clean Architecture. Key constraints:
- Storage is purely in-memory (per-service).
- Inter-service communication uses gRPC (sync) and NATS (async).
- Outbox pattern is implemented locally in `task-service` and `matching-service`.

## Goals / Non-Goals

**Goals:**
- Implement a complete, decoupled event-driven rejection and automatic re-matching system.
- Integrate `geo-service` to apply physical distance as a tie-breaker when ratings are identical.
- Enforce a strict recursion limit of 3 reassignments.
- Notify the client about task reassignments automatically.

**Non-Goals:**
- Persisting state across application restarts (all data remains in-memory).
- Creating a separate service for task matches/offers (we extend `task-service`, `matching-service`, and `notification-service`).

## Decisions

### 1. API Contract Updates (Protobuf)
We introduce the `RejectTask` RPC to allow a worker to reject a task.

- **`proto/task/v1/task.proto`**:
  ```protobuf
  rpc RejectTask(RejectTaskRequest) returns (RejectTaskResponse);

  message RejectTaskRequest {
    string task_id = 1;
    string worker_id = 2;
  }

  message RejectTaskResponse {
    string task_id = 1;
    string status = 2;
  }
  ```
- **`proto/api-gateway/v1/gateway.proto`**:
  Add `RejectTask` to `GatewayService`.

---

### 2. Service and Clean Architecture Layer Mapping

#### A. `api-gateway`
- **Handler (`handler/http.go`, `handler/grpc.go`)**: 
  - Add REST route: `POST /api/v1/tasks/:id/reject` taking JSON `{"worker_id": "worker_id"}`.
  - Implement gRPC `RejectTask` in `GatewayGRPCHandler` forwarding to `task-service`.
- **Gateway (`gateway/task.go`)**: 
  - Update `TaskProvider` interface and implement the client wrapper for the `task-service`'s `RejectTask` RPC.

#### B. `task-service`
- **Domain (`domain/models.go`)**:
  - Add status constant `TaskStatusFailed = "failed"`.
  - Introduce `TaskRejectedEvent` domain event structure.
- **Usecase (`usecase/task.go`)**:
  - Implement `RejectTask(ctx, taskID, workerID)`:
    1. Retrieve the task from repo. Verify `Status == "assigned"` and `AssignedWorkerID == workerID`.
    2. Increment `ReassignmentCount`.
    3. If `ReassignmentCount > 3`: Set status to `TaskStatusFailed` and clear `AssignedWorkerID`.
    4. If `ReassignmentCount <= 3`: Set status to `TaskStatusOpen` (to allow re-assignment) and clear `AssignedWorkerID`.
    5. Save task.
    6. If `ReassignmentCount <= 3`, write outbox event to subject `task.rejected`.
- **Repository (`repository/memory.go`)**:
  - Support updating a task's status and assignment fields atomically under mutex.
- **Infrastructure / Subscribers (`infra/subscriber.go`, `infra/outbox.go`)**:
  - **Subscribe to `match.found`**: Listen to `match.found` to transition task to `assigned` status and set `AssignedWorkerID`.
  - **Subscribe to `match.failed`**: Listen to `match.failed` to transition task to `failed` status.
  - **Outbox**: Publish `task.rejected` to NATS.

#### C. `matching-service`
- **Domain (`domain/models.go`)**:
  - Enrich `WorkerInfo` to include `CityID` returned by `worker-facade`.
- **Gateway (`gateway/geo.go`)**:
  - Implement a `GeoGateway` implementing `GeoProvider` interface:
    ```go
    type GeoProvider interface {
        GetDistance(ctx context.Context, cityFrom, cityTo string) (float64, error)
    }
    ```
- **Usecase (`usecase/matching.go`)**:
  - Update matching logic: Fetch distance for candidates via `GeoProvider`.
  - Update candidate sorting to sort by `rating` descending, with `distance` ascending as a tie-breaker:
    ```go
    sort.Slice(candidates, func(i, j int) bool {
        if candidates[i].rating != candidates[j].rating {
            return candidates[i].rating > candidates[j].rating
        }
        return candidates[i].distance < candidates[j].distance
    })
    ```
- **Infrastructure / Subscribers (`infra/subscriber.go`)**:
  - **Subscribe to `task.rejected`**:
    1. Decode rejection event.
    2. Fetch `MatchResult` by `task_id` (via memory search).
    3. If `reassignment_count < len(Candidates)`:
       - Select `nextCandidate := Candidates[reassignment_count]`.
       - Write outbox event `match.found` carrying `reassignment_count`, `client_id`, and `nextCandidate` details.
    4. If no more candidates exist:
       - Write outbox event `match.failed` carrying `task_id`.

#### D. `notification-service`
- **Domain / Usecase (`usecase/notification.go`)**:
  - Enrich `MatchFoundEvent` to parse `reassignment_count` and `client_id`.
  - In `HandleMatchFound`:
    - Send standard task offer notification to the worker.
    - If `reassignment_count > 0`, send a notification to the client (`ClientID`) stating the task has been reassigned to a new freelancer.

---

### 3. NATS Subject Payloads

- **Subject `task.rejected`**:
  ```json
  {
    "task_id": "string",
    "worker_id": "string",
    "reassignment_count": 1,
    "description": "string",
    "city": "string",
    "client_id": "string"
  }
  ```
- **Subject `match.found`** (enriched):
  ```json
  {
    "task_id": "string",
    "worker_id": "string",
    "worker_name": "string",
    "match_id": "string",
    "reassignment_count": 1,
    "client_id": "string"
  }
  ```
- **Subject `match.failed`**:
  ```json
  {
    "task_id": "string"
  }
  ```

## Risks / Trade-offs

- **[Risk] Race Condition on Concurrent Rejections** → *Mitigation:* The `task-service` enforces validation of the current assignment and updates the task using lock-protected storage operations. Since rejections are synchronous RPCs initiated by the worker, they are validated before any events are published.
- **[Risk] Network Overhead on Geo-distance Lookup** → *Mitigation:* Distance calculation only occurs during the initial match creation and candidate ranking. Because sorted candidates are saved inside `MatchResult`, reassignments index into the pre-computed array directly with $O(1)$ complexity.
