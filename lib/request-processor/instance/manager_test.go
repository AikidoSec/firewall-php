package instance_test

import (
	"main/context"
	"main/instance"
	"testing"
	"unsafe"
)

func TestCallbackIsRegisteredBeforeRequestInitialization(t *testing.T) {
	callbacks := [2]byte{}
	for i := range callbacks {
		threadID := uint64(i + 1)
		callback := unsafe.Pointer(&callbacks[i])
		ptr := instance.CreateInstance(threadID, callback)
		t.Cleanup(func() { instance.DestroyInstance(threadID) })
		processor := instance.GetInstance(ptr)
		if processor.GetContextCallback() != callback {
			t.Fatal("callback was not registered when the instance was created")
		}
		if reused := instance.CreateInstance(threadID, nil); reused != ptr || processor.GetContextCallback() != callback {
			t.Fatal("reusing the instance replaced its callback")
		}
		for request := 0; request < 2; request++ {
			previousContext := processor.GetRequestContext()
			if !context.Init(ptr, func(*instance.RequestProcessorInstance, int, ...int64) string { return "" }) {
				t.Fatal("request initialization failed")
			}
			if processor.GetRequestContext() == previousContext {
				t.Fatal("request initialization retained the previous request context")
			}
			if processor.GetContextCallback() != callback {
				t.Fatal("request initialization changed the instance callback")
			}
		}
	}
}
