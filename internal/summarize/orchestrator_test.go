package summarize

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSummarizer returns canned summaries based on input name; blocks for delay.
type fakeSummarizer struct {
	delay     time.Duration
	failNames map[string]error
	active    atomic.Int32
	peak      atomic.Int32
}

func (f *fakeSummarizer) Name() string     { return "fake" }
func (f *fakeSummarizer) TokenBudget() int { return 0 }
func (f *fakeSummarizer) Summarize(ctx context.Context, in RepoInput) (Summary, error) {
	n := f.active.Add(1)
	for {
		peak := f.peak.Load()
		if n <= peak || f.peak.CompareAndSwap(peak, n) {
			break
		}
	}
	defer f.active.Add(-1)

	if err, ok := f.failNames[in.Name]; ok {
		return Summary{}, err
	}
	select {
	case <-ctx.Done():
		// Mirror real providers: a deadline is a timeout, anything else
		// (e.g. Ctrl-C) surfaces as the context's own error.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Summary{}, ErrTimeout
		}
		return Summary{}, ctx.Err()
	case <-time.After(f.delay):
	}
	return Summary{Bullets: []string{"summarized " + in.Name}, Provider: "fake"}, nil
}

func TestRun_PreservesOrder(t *testing.T) {
	f := &fakeSummarizer{delay: 5 * time.Millisecond}
	inputs := []RepoInput{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	got := Run(context.Background(), f, inputs, 2, time.Second)
	if len(got) != 3 {
		t.Fatalf("want 3 results, got %d", len(got))
	}
	for i, want := range []string{"a", "b", "c"} {
		if got[i].Name != want {
			t.Errorf("result[%d].Name = %q, want %q", i, got[i].Name, want)
		}
	}
}

func TestRun_RespectsConcurrencyCap(t *testing.T) {
	f := &fakeSummarizer{delay: 50 * time.Millisecond}
	inputs := make([]RepoInput, 6)
	for i := range inputs {
		inputs[i] = RepoInput{Name: fmt.Sprintf("r%d", i)}
	}
	_ = Run(context.Background(), f, inputs, 2, time.Second)
	if peak := f.peak.Load(); peak > 2 {
		t.Errorf("peak concurrent calls = %d, expected <= 2", peak)
	}
}

func TestRun_PerRepoErrorDoesNotPropagate(t *testing.T) {
	f := &fakeSummarizer{
		delay:     2 * time.Millisecond,
		failNames: map[string]error{"bad": errors.New("boom")},
	}
	inputs := []RepoInput{{Name: "good"}, {Name: "bad"}, {Name: "also-good"}}
	got := Run(context.Background(), f, inputs, 3, time.Second)
	if got[0].Err != nil || got[0].Summary == nil {
		t.Errorf("good repo should have summary, got err=%v summary=%v", got[0].Err, got[0].Summary)
	}
	if got[1].Err == nil {
		t.Errorf("bad repo should have error")
	}
	if got[2].Err != nil || got[2].Summary == nil {
		t.Errorf("also-good repo should have summary, got err=%v", got[2].Err)
	}
}

func TestRun_TimeoutPropagates(t *testing.T) {
	f := &fakeSummarizer{delay: 100 * time.Millisecond}
	inputs := []RepoInput{{Name: "slow"}}
	got := Run(context.Background(), f, inputs, 1, 10*time.Millisecond)
	if !errors.Is(got[0].Err, ErrTimeout) {
		t.Errorf("expected ErrTimeout, got %v", got[0].Err)
	}
}

func TestRun_CancelStopsInFlightWork(t *testing.T) {
	f := &fakeSummarizer{delay: 5 * time.Second}
	inputs := []RepoInput{{Name: "a"}, {Name: "b"}}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)

	start := time.Now()
	// Generous per-call timeout: only the cancel should end these calls.
	got := Run(ctx, f, inputs, 2, time.Minute)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Run took %v after cancel; in-flight work was not stopped", elapsed)
	}
	for i, r := range got {
		if !errors.Is(r.Err, context.Canceled) {
			t.Errorf("result[%d].Err = %v, want context.Canceled", i, r.Err)
		}
		if errors.Is(r.Err, ErrTimeout) {
			t.Errorf("result[%d] reported a timeout for a cancellation", i)
		}
	}
}
