package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

type MemoryTaskRepository struct {
	mu     sync.Mutex
	tasks  map[string]*domain.Task
	outbox []*domain.OutboxEvent
	seq    int
	evtSeq int
}

func NewMemoryTaskRepository() *MemoryTaskRepository {
	r := &MemoryTaskRepository{
		tasks: make(map[string]*domain.Task),
		seq:   5,
	}
	r.seedTasks()
	return r
}

func (r *MemoryTaskRepository) seedTasks() {
	seeds := []struct {
		id          string
		description string
		clientID    string
		city        string
	}{
		{"task-1", "Fix leaking faucet in the kitchen", "client-1", "Moscow"},
		{"task-2", "Install new electrical outlets in the living room", "client-1", "Moscow"},
		{"task-3", "Paint walls in 2-bedroom apartment", "client-2", "Saint Petersburg"},
		{"task-4", "Assemble IKEA furniture set", "client-3", "Novosibirsk"},
		{"task-5", "Deep cleaning of 3-bedroom house", "client-2", "Moscow"},
	}
	for _, seed := range seeds {
		r.tasks[seed.id] = &domain.Task{
			ID:          seed.id,
			Description: seed.description,
			ClientID:    seed.clientID,
			City:        seed.city,
			Status:      domain.TaskStatusOpen,
		}
	}
}

func (r *MemoryTaskRepository) NextID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	return fmt.Sprintf("task-%d", r.seq)
}

func (r *MemoryTaskRepository) CreateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cp := *task
	cp.RejectedWorkerIDs = append([]string(nil), task.RejectedWorkerIDs...)
	r.tasks[task.ID] = &cp

	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return nil
}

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

func (r *MemoryTaskRepository) List(clientID string) ([]domain.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var tasks []domain.Task
	for _, t := range r.tasks {
		if clientID == "" || t.ClientID == clientID {
			tasks = append(tasks, *t)
		}
	}
	return tasks, nil
}

func (r *MemoryTaskRepository) PollEvents() []domain.OutboxEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	var result []domain.OutboxEvent
	for _, e := range r.outbox {
		if !e.Published {
			result = append(result, *e)
		}
	}
	return result
}

func (r *MemoryTaskRepository) MarkPublished(eventID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, e := range r.outbox {
		if e.ID == eventID {
			e.Published = true
			return
		}
	}
}
