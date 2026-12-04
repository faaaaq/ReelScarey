package music

import (
	"context"
	"strings"
	"testing"
)

// panickingProber simulates a defect inside a job handler. The worker must
// recover, record a durable failure and keep the process alive.
type panickingProber struct{}

func (panickingProber) ProbeAudio(context.Context, string) (AudioTags, error) {
	panic("test prober panic")
}

func TestConversionPanicMarksJobFailed(t *testing.T) {
	ctx := context.Background()
	s, _, _, _, fileID := conversionFixture(t)
	s.SetProber(panickingProber{})
	id, err := s.EnqueueConversion(ctx, ConversionKindLibrary, fileID, "opus-high", 5)
	if err != nil {
		t.Fatal(err)
	}
	worked, err := s.processConversion(ctx)
	if err != nil {
		t.Fatalf("panicking conversion returned a worker error: %v", err)
	}
	if !worked {
		t.Fatal("conversion was not claimed")
	}
	job, err := s.loadConversion(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if job.State != "failed" {
		t.Fatalf("panicking conversion state = %q, want failed (%+v)", job.State, job)
	}
	if !strings.Contains(job.Error, "unexpectedly") {
		t.Fatalf("panicking conversion error = %q, want an honest failure message", job.Error)
	}
}
