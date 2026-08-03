package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
)

type GatewayHTTPHandler struct {
	uc GatewayUseCase
}

func NewGatewayHTTPHandler(uc GatewayUseCase) *GatewayHTTPHandler {
	return &GatewayHTTPHandler{uc: uc}
}

func (h *GatewayHTTPHandler) HandleCreateTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Description string `json:"description"`
		ClientID    string `json:"client_id"`
		City        string `json:"city"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	taskID, err := h.uc.CreateTask(r.Context(), domain.CreateTaskParams{
		Description: body.Description,
		ClientID:    body.ClientID,
		City:        body.City,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"task_id": taskID})
}

func (h *GatewayHTTPHandler) HandleGetTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/"), "/")
	taskID := parts[0]
	if taskID == "" {
		http.Error(w, "task_id is required", http.StatusBadRequest)
		return
	}
	task, err := h.uc.GetTask(r.Context(), taskID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"task_id":            task.ID,
		"description":        task.Description,
		"status":             task.Status,
		"assigned_worker_id": task.AssignedWorkerID,
		"reassignment_count": task.ReassignmentCount,
	})
}

func (h *GatewayHTTPHandler) HandleListTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clientID := r.URL.Query().Get("client_id")
	tasks, err := h.uc.ListTasks(r.Context(), clientID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type taskJSON struct {
		ID                string `json:"id"`
		Description       string `json:"description"`
		Status            string `json:"status"`
		AssignedWorkerID  string `json:"assigned_worker_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
	}
	var result []taskJSON
	for _, t := range tasks {
		result = append(result, taskJSON{
			ID:                t.ID,
			Description:       t.Description,
			Status:            t.Status,
			AssignedWorkerID:  t.AssignedWorkerID,
			ReassignmentCount: t.ReassignmentCount,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"tasks": result})
}

func (h *GatewayHTTPHandler) HandleRejectTaskOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	taskID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/"), "/reject")
	taskID = strings.TrimSuffix(taskID, "/")
	if taskID == "" {
		http.Error(w, "task_id is required", http.StatusBadRequest)
		return
	}

	var body struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	task, err := h.uc.RejectTaskOffer(r.Context(), domain.RejectTaskOfferParams{
		TaskID:   taskID,
		WorkerID: body.WorkerID,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"task_id":            task.ID,
		"description":        task.Description,
		"status":             task.Status,
		"assigned_worker_id": task.AssignedWorkerID,
		"reassignment_count": task.ReassignmentCount,
	})
}
