package phpcallback

/*
#include "../../../../API.h"
#include <string.h>

static CallbackResult method(int id, const size_t *max_bytes) {
    const char value[] = "POST";
    const size_t size = sizeof(value) - 1;
    if (id != CONTEXT_METHOD || !callback_result_fits(size, max_bytes)) {
        return (CallbackResult){0};
    }
    return (CallbackResult){strdup(value), size};
}

static ContextCallback method_callback(void) { return method; }
*/
import "C"
import "unsafe"

const MethodID = C.CONTEXT_METHOD

func Method() unsafe.Pointer { return unsafe.Pointer(C.method_callback()) }
