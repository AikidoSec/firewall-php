package context

import (
	"main/context/testdata/phpcallback"
	"main/instance"
	"testing"
)

func TestPHPContextCallbackByteLimit(t *testing.T) {
	inst := instance.NewRequestProcessorInstance(1)
	inst.SetContextCallback(phpcallback.Method())

	for _, tc := range []struct {
		name  string
		limit []int64
		want  string
	}{
		{"omitted", nil, "POST"},
		{"zero", []int64{0}, ""},
		{"too small", []int64{3}, ""},
		{"exact fit", []int64{4}, "POST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PHPContextCallback(inst, phpcallback.MethodID, tc.limit...); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetUserReplacesAndNormalizesUser(t *testing.T) {
	requestInstance := LoadForUnitTests(nil)
	defer UnloadForUnitTests()

	if !SetUser(requestInstance, "first\xff-id", "first\xfe-name") {
		t.Fatal("failed to set first user")
	}
	if id := GetUserId(requestInstance); id != "first-id" {
		t.Fatalf("expected normalized user ID, got %q", id)
	}
	if name := GetUserName(requestInstance); name != "first-name" {
		t.Fatalf("expected normalized user name, got %q", name)
	}

	if !SetUser(requestInstance, "second-id", "second-name") {
		t.Fatal("failed to replace user")
	}
	if id := GetUserId(requestInstance); id != "second-id" {
		t.Fatalf("expected replaced user ID, got %q", id)
	}
	if name := GetUserName(requestInstance); name != "second-name" {
		t.Fatalf("expected replaced user name, got %q", name)
	}
}

func TestTryTrackCustomEventLimitsEventsPerRequest(t *testing.T) {
	requestInstance := LoadForUnitTests(nil)
	defer UnloadForUnitTests()

	for i := 0; i < maxCustomEventsPerRequest; i++ {
		if !TryTrackCustomEvent(requestInstance) {
			t.Fatalf("expected event %d to be accepted", i+1)
		}
	}
	if TryTrackCustomEvent(requestInstance) {
		t.Fatal("expected event over the per-request limit to be dropped")
	}

	ctx := GetContext(requestInstance)
	if ctx.customEventsTracked != maxCustomEventsPerRequest {
		t.Fatalf("expected %d tracked events, got %d", maxCustomEventsPerRequest, ctx.customEventsTracked)
	}
	if !ctx.customEventLimitWarningLogged {
		t.Fatal("expected the event limit warning to be marked as logged")
	}

	Clear(requestInstance)
	if !TryTrackCustomEvent(requestInstance) {
		t.Fatal("expected a new request to have a fresh event allowance")
	}
}
