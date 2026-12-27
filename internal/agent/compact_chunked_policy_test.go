package agent

import (
	"context"
	"strings"
	"testing"

	"reasonix/internal/event"
	"reasonix/internal/tool"
)

// A pressure compaction whose single summary hits the output limit recovers
// through the fragment path instead of dropping to a lossy truncation.
func TestPressureCompactionUsesChunkedFallbackOnSizeFailure(t *testing.T) {
	prov := &extractStubProvider{failFirst: 1, reply: "digest"}
	a := agentOverForce(t, prov, foldableSessionOverForce(12))
	if err := prepareContext(context.Background(), a, CompactionTriggerPressure); err != nil {
		t.Fatalf("prepare = %v, want chunked recovery", err)
	}
	if degradedFold(a) {
		t.Fatal("pressure compaction must install the recovered digest, not a fabricated summary")
	}
	if truncatedRescue(a) {
		t.Fatalf("receipt = %+v, want a chunked digest, not the truncation rescue", a.sess.compactionState.LastReceipt)
	}
	if prov.calls < 3 {
		t.Fatalf("provider calls = %d, want the truncated attempt plus chunked recovery", prov.calls)
	}
	if got := latestDigest(a.sess.compactionState.Projection.Messages); !strings.Contains(got, "digest") {
		t.Fatalf("digest = %q, want the chunked summary", got)
	}
}

func TestExplicitChunkedFallbackStillRuns(t *testing.T) {
	prov := &extractStubProvider{failFirst: 1, reply: "digest"}
	a := New(prov, tool.NewRegistry(), extractStubSession(), Options{}, event.Discard)
	fold := a.Session().Snapshot()
	if _, _, err := a.foldSummaryWithChunkedFallback(context.Background(), CompactionTriggerManual, fold, "focus", 321, SummaryInputCachePrefix); err != nil {
		t.Fatalf("explicit chunked fallback: %v", err)
	}
	if prov.calls < 2 {
		t.Fatalf("provider calls = %d, want the failed summary plus chunked recovery", prov.calls)
	}
}
