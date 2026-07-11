package domain

import "testing"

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
		MatchID:         "m1",
		TaskID:          "t1",
		Candidates:      []MatchCandidate{{WorkerID: "w1"}, {WorkerID: "w2"}, {WorkerID: "w3"}},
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
		MatchID:         "m1",
		TaskID:          "t1",
		Candidates:      []MatchCandidate{{WorkerID: "w1"}},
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
}
