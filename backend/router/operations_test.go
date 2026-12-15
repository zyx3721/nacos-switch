package router

import (
	"testing"
	"time"

	"nacos-switch-backend/internal/domain"
)

func TestApplyVerifyRemainingRoundsUp(t *testing.T) {
	operation := domain.Operation{
		VerifyStatus:     "pending",
		VerifyDeadlineAt: time.Now().Add(4900 * time.Millisecond).UTC().Format(time.RFC3339),
	}
	app := &App{}
	app.applyVerifyRemaining(&operation)
	if operation.RemainingSec != 5 {
		t.Fatalf("remainingSec = %d, want 5", operation.RemainingSec)
	}
}

func TestApplyVerifyRemainingSkipsFinished(t *testing.T) {
	operation := domain.Operation{VerifyStatus: "success", RemainingSec: 9}
	app := &App{}
	app.applyVerifyRemaining(&operation)
	if operation.RemainingSec != 9 {
		t.Fatalf("remainingSec = %d, want unchanged", operation.RemainingSec)
	}
}
