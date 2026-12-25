package videoprogress

import (
	"testing"
	"time"
)

func TestComputeMetricsPermanentCompletion(t *testing.T) {
	now := time.Now().UTC()
	vp := &VideoProgress{
		TotalDuration:   100,
		WatchTime:       90,
		ViewingSessions: []ViewingSession{{WatchedSeconds: 90, LastPosition: 90}},
	}
	ComputeMetrics(vp, now)
	if vp.ProgressPercentage != 90 || !vp.IsCompleted || vp.Status != "completed" || vp.CompletedAt == nil {
		t.Fatalf("expected completed at 90%%, got %+v", vp)
	}
	// Rewinding must never undo completion.
	vp.WatchTime = 10
	vp.ViewingSessions[0].LastPosition = 5
	ComputeMetrics(vp, now.Add(time.Minute))
	if !vp.IsCompleted || vp.Status != "completed" {
		t.Fatalf("expected completion to remain permanent, got %+v", vp)
	}
}

func TestComputeUnderstandingLevelZeroAndClamp(t *testing.T) {
	zero := 0.0
	hundred := 100.0
	if lvl, ok := ComputeUnderstandingLevel(&zero, &zero, &zero); !ok || lvl != 1 {
		t.Fatalf("expected level=1 (clamped) for zero scores, got (%d, %v)", lvl, ok)
	}
	if lvl, ok := ComputeUnderstandingLevel(&zero, &hundred, nil); !ok || lvl != 3 {
		t.Fatalf("expected level=3 for avg(0,100)=50, got (%d, %v)", lvl, ok)
	}
	if _, ok := ComputeUnderstandingLevel(nil, nil, nil); ok {
		t.Fatal("expected ok=false when all metrics nil")
	}
}
