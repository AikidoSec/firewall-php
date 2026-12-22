#include "Includes.h"
#include "Zend/zend_closures.h"
#include <cstdlib>

AIKIDO_HANDLER_FUNCTION(handle_pre_curl_exec) {
    scopedTimer.SetSink(sink, "outgoing_http_op");

    zval *curlHandle = NULL;

    ZEND_PARSE_PARAMETERS_START(1, 1)
#if PHP_VERSION_ID >= 80000
    Z_PARAM_OBJECT(curlHandle)
#else
    Z_PARAM_RESOURCE(curlHandle)
#endif
    ZEND_PARSE_PARAMETERS_END();

    auto& eventCacheStack = AIKIDO_GLOBAL(eventCacheStack);
    auto& requestCache = AIKIDO_GLOBAL(requestCache);
    eventCacheStack.Top().outgoingRequestUrl = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_EFFECTIVE_URL);
    eventCacheStack.Top().outgoingRequestPort = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_PRIMARY_PORT);

    // if requestCache.outgoingRequestUrl is not empty, we check if it's a redirect
    if (!requestCache.outgoingRequestUrl.empty()) {
        json outgoingRequestUrlJson = CallPhpFunctionParseUrl(eventCacheStack.Top().outgoingRequestUrl);
        json outgoingRequestRedirectUrlJson = CallPhpFunctionParseUrl(requestCache.outgoingRequestRedirectUrl);

        // if the host and port are the same, we use the initial URL, otherwise we use the effective URL
        if (!outgoingRequestUrlJson.empty() && !outgoingRequestRedirectUrlJson.empty() &&
            outgoingRequestUrlJson["host"] == outgoingRequestRedirectUrlJson["host"] && 
            outgoingRequestUrlJson["port"] == outgoingRequestRedirectUrlJson["port"]) {

            eventCacheStack.Top().outgoingRequestUrl = requestCache.outgoingRequestUrl;
        } else {
            // if previous outgoingRequestRedirectUrl it's different from outgoingRequestUrl it means that it's a new request 
            // so we reset the outgoingRequestUrl
            requestCache.outgoingRequestUrl = "";
        }
    }

    if (eventCacheStack.Top().outgoingRequestUrl.empty()) return;

    if (Z_TYPE_P(curlHandle) == IS_OBJECT) eventCacheStack.Top().activeCurlHandle = Z_OBJ_P(curlHandle);
    eventId = EVENT_PRE_OUTGOING_REQUEST;
    eventCacheStack.Top().moduleName = "curl";
}

static bool IsJsonPost(zval* handle) {
    // PHP's cURL extension can use a newer libcurl than the headers used to build Zen.
    auto* method = zend_get_constant_str(ZEND_STRL("CURLINFO_EFFECTIVE_METHOD"));
    if (!method || Z_TYPE_P(method) != IS_LONG) return false;
    if (CallPhpFunctionCurlGetInfo(handle, Z_LVAL_P(method)) != "POST") return false;

    auto type = ToLowercase(CallPhpFunctionCurlGetInfo(handle, CURLINFO_CONTENT_TYPE));
    type = type.substr(0, type.find(';'));
    const bool jsonSuffix = type.size() >= 5 && type.compare(type.size() - 5, 5, "+json") == 0;
    return type == "application/json" || jsonSuffix;
}

static constexpr size_t maxBodyBytes = 2 * 1024 * 1024;

static bool PrepareCurlResponse(zval* handle, std::string& body) {
    if (!IsJsonPost(handle)) return false;
    auto url = CallPhpFunctionCurlGetInfo(handle, CURLINFO_EFFECTIVE_URL);
    if (!AIKIDO_GLOBAL(requestProcessorInstance).IsAIURL(url)) return false;

    auto length = CallPhpFunctionCurlGetInfo(handle, CURLINFO_CONTENT_LENGTH_DOWNLOAD_T);
    const long bytes = std::strtol(length.c_str(), nullptr, 10);
    if (bytes > 0 && static_cast<size_t>(bytes) <= maxBodyBytes) body.reserve(bytes);
    return true;
}

static ZEND_NAMED_FUNCTION(CurlWrite) {
    if (ZEND_NUM_ARGS() != 2 || !getThis()) return;
    auto* handle = ZEND_CALL_ARG(execute_data, 1);
    auto* chunk = ZEND_CALL_ARG(execute_data, 2);
    auto& stack = AIKIDO_GLOBAL(eventCacheStack);
    if (!stack.Empty() && Z_TYPE_P(handle) == IS_OBJECT &&
        stack.Top().activeCurlHandle == Z_OBJ_P(handle) && Z_TYPE_P(chunk) == IS_STRING) {
        auto& event = stack.Top();
        try {
            auto& body = event.curlResponseBody;
            if ((body.empty() && !PrepareCurlResponse(handle, body)) || Z_STRLEN_P(chunk) > maxBodyBytes - body.size()) {
                event.activeCurlHandle = nullptr;
            } else {
                body.append(Z_STRVAL_P(chunk), Z_STRLEN_P(chunk));
            }
        } catch (const std::exception&) {
            event.activeCurlHandle = nullptr;
        }
    }

    call_user_function(EG(function_table), nullptr, getThis(), return_value, 2, handle);
}

AIKIDO_HANDLER_FUNCTION(handle_pre_curl_setopt) {
    if (ZEND_NUM_ARGS() < 2) return;
    auto* option = ZEND_CALL_ARG(execute_data, 2);
    zval* callback = nullptr;
    if (ZEND_NUM_ARGS() == 3 && Z_TYPE_P(option) == IS_LONG && Z_LVAL_P(option) == CURLOPT_WRITEFUNCTION) {
        callback = ZEND_CALL_ARG(execute_data, 3);
    } else if (ZEND_NUM_ARGS() == 2 && Z_TYPE_P(option) == IS_ARRAY &&
               zend_hash_index_exists(Z_ARRVAL_P(option), CURLOPT_WRITEFUNCTION)) {
        SEPARATE_ARRAY(option);
        callback = zend_hash_index_find(Z_ARRVAL_P(option), CURLOPT_WRITEFUNCTION);
    }
    if (!callback || Z_TYPE_P(callback) != IS_OBJECT || Z_OBJCE_P(callback) != zend_ce_closure) return;

    if (!zend_get_constant_str(ZEND_STRL("CURLINFO_EFFECTIVE_METHOD"))) return;

    // PHP 8.6 changed the bound object parameter of zend_create_closure from zval* to zend_object*.
    struct ClosureThis {
        zval* value;
        operator zval*() const { return value; }
        operator zend_object*() const { return Z_OBJ_P(value); }
    };

    // Binding the original closure as $this lets cURL manage its lifetime across copies and resets.
    zend_function wrapper = {};
    wrapper.type = ZEND_INTERNAL_FUNCTION;
    wrapper.common.function_name = zend_string_init(ZEND_STRL("aikido_curl_write"), 0);
    wrapper.common.scope = zend_ce_closure;
    wrapper.internal_function.handler = CurlWrite;
    zval wrapped;
    zend_create_closure(&wrapped, &wrapper, zend_ce_closure, zend_ce_closure, ClosureThis{callback});
    zend_string_release(wrapper.common.function_name);
    zval_ptr_dtor(callback);
    ZVAL_COPY_VALUE(callback, &wrapped);
}

static void CaptureCurlResponse(zval* handle, const std::string& url, const std::string& status, zval* result) {
    if (EG(exception) || status.size() != 3 || status[0] != '2') return;

    GoString body;
    if (Z_TYPE_P(result) == IS_STRING) {
        if (!IsJsonPost(handle)) return;
        body = GoString{Z_STRVAL_P(result), static_cast<ptrdiff_t>(Z_STRLEN_P(result))};
    } else {
        const auto& event = AIKIDO_GLOBAL(eventCacheStack).Top();
        if (Z_TYPE_P(result) != IS_TRUE || !event.activeCurlHandle || event.curlResponseBody.empty()) return;
        body = GoCreateString(event.curlResponseBody);
    }

    AIKIDO_GLOBAL(requestProcessorInstance).CaptureAIResponse(url, body);
}

AIKIDO_HANDLER_FUNCTION(handle_post_curl_exec) {
    zval *curlHandle = NULL;

// Curl handles changed between PHP 7 & PHP 8 - so we need different extraction
#if PHP_VERSION_ID >= 80000
    ZEND_PARSE_PARAMETERS_START(1, 1)
    Z_PARAM_OBJECT(curlHandle)
    ZEND_PARSE_PARAMETERS_END();
#else
    ZEND_PARSE_PARAMETERS_START(1, 1)
    Z_PARAM_RESOURCE(curlHandle)
    ZEND_PARSE_PARAMETERS_END();
#endif

    auto& eventCacheStack = AIKIDO_GLOBAL(eventCacheStack);
    auto& requestCache = AIKIDO_GLOBAL(requestCache);
    eventCacheStack.Top().moduleName = "curl";
    eventCacheStack.Top().outgoingRequestEffectiveUrl = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_EFFECTIVE_URL);
    eventCacheStack.Top().outgoingRequestEffectiveUrlPort = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_PRIMARY_PORT);
    eventCacheStack.Top().outgoingRequestResolvedIp = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_PRIMARY_IP);
    std::string outgoingRequestResponseCode = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_RESPONSE_CODE);
    
    // if outgoingRequestResponseCode starts with 3, it's a redirect 
    if (!outgoingRequestResponseCode.empty() && outgoingRequestResponseCode.substr(0, 1) == "3") {
        requestCache.outgoingRequestRedirectUrl = CallPhpFunctionCurlGetInfo(curlHandle, CURLINFO_REDIRECT_URL);  
  
        // if it's the first redirect
        if (requestCache.outgoingRequestUrl.empty()) {
            requestCache.outgoingRequestUrl = eventCacheStack.Top().outgoingRequestEffectiveUrl;
        }
    } 
    else {
        requestCache.outgoingRequestUrl = "";
        requestCache.outgoingRequestRedirectUrl = "";
    }

    // Run the destination checks before reporting usage from the response.
    EVENT_ID outgoingEvent = EVENT_POST_OUTGOING_REQUEST;
    if (aikido_process_event(outgoingEvent, sink) == CONTINUE) {
        CaptureCurlResponse(curlHandle, eventCacheStack.Top().outgoingRequestEffectiveUrl, outgoingRequestResponseCode, return_value);
    }
}
