package alerts

import (
	"context"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestAPanickedPassReadsAsAFailedEvaluation(t *testing.T) {
	log := testutil.CaptureLog(t)
	broken := true
	service, _ := newTestService(t, openStore(t), false, Signals{Secrets: map[string]func(context.Context) (bool, error){
		"llm": func(context.Context) (bool, error) {
			if broken {
				panic("synthetic signal")
			}
			return false, nil
		},
	}})
	service.Tick(context.Background())
	if !service.status.evaluationFailed || service.status.evaluatedAt.IsZero() {
		t.Fatalf("status=%+v", service.status)
	}
	if text := log.String(); !strings.Contains(text, "loop=alerts") || !strings.Contains(text, "synthetic signal") {
		t.Fatal(text)
	}
	broken = false
	service.Tick(context.Background())
	if service.status.evaluationFailed {
		t.Fatal("the next pass still reads as failed")
	}
}
