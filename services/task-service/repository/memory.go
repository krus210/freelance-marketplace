package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const declinedSetKeyFmt = "%s:%s"

type MemoryTaskRepository struct {
	mu          sync.Mutex
	tasks       map[string]*domain.Task
	outbox      []*domain.OutboxEvent
	seq         int
	evtSeq      int
	declinedSet map[string]bool
}

func NewMemoryTaskRepository() *MemoryTaskRepository {
	r := &MemoryTaskRepository{
		tasks:       make(map[string]*domain.Task),
		declinedSet: make(map[string]bool),
		seq:         5,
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
		cityID      string
	}{
		{"task-1", "Fix leaking faucet in the kitchen", "client-1", "Moscow", "city-msk"},
		{"task-2", "Install new electrical outlets in the living room", "client-1", "Moscow", "city-msk"},
		{"task-3", "Paint walls in 2-bedroom apartment", "client-2", "Saint Petersburg", "city-spb"},
		{"task-4", "Assemble IKEA furniture set", "client-3", "Novosibirsk", "city-nsk"},
		{"task-5", "Deep cleaning of 3-bedroom house", "client-2", "Moscow", "city-msk"},
	}
	for _, seed := range seeds {
		r.tasks[seed.id] = &domain.Task{
			ID:          seed.id,
			Description: seed.description,
			ClientID:    seed.clientID,
			City:        seed.city,
			CityID:      seed.cityID,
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

	copy := *task
	r.tasks[task.ID] = &copy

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
		return nil, domain.ErrNotFound
	}
	copy := *task
	return &copy, nil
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

func (r *MemoryTaskRepository) UpdateTask(task *domain.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	copy := *task
	r.tasks[task.ID] = &copy
	return nil
}

func (r *MemoryTaskRepository) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	copy := *task
	r.tasks[task.ID] = &copy
	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return nil
}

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
	copy := *updatedTask
	r.tasks[taskID] = &copy
	r.declinedSet[key] = true
	r.evtSeq++
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      fmt.Sprintf("evt-%d", r.evtSeq),
		Subject: subject,
		Payload: payload,
	})
	return false, nil
}

func (r *MemoryTaskRepository) IsDeclined(taskID, workerID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.declinedSet[fmt.Sprintf(declinedSetKeyFmt, taskID, workerID)]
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
