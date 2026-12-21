#include <stdlib.h>

enum EVENT_ID {
    NO_EVENT_ID,

    EVENT_PRE_REQUEST,
    EVENT_POST_REQUEST,
    EVENT_TRACK,
    EVENT_SET_RATE_LIMIT_GROUP,
    EVENT_REGISTER_PARAM_MATCHER,
    EVENT_GET_AUTO_BLOCKING_STATUS,
    EVENT_GET_BLOCKING_STATUS,
    EVENT_GET_WHITELISTED_STATUS,
    EVENT_GET_IS_IP_BYPASSED,
    EVENT_PRE_OUTGOING_REQUEST,
    EVENT_POST_OUTGOING_REQUEST,
    EVENT_PRE_SHELL_EXECUTED,
    EVENT_PRE_PATH_ACCESSED,
    EVENT_PRE_SQL_QUERY_EXECUTED,
    EVENT_WORKER_SIDEQUEST,

    MAX_EVENT_ID
};

enum CALLBACK_ID {
    NO_CALLBACK_ID,

    CONTEXT_REMOTE_ADDRESS,
    CONTEXT_HTTPS,
    CONTEXT_METHOD,
    CONTEXT_ROUTE,
    CONTEXT_URL,
    CONTEXT_QUERY,
    CONTEXT_STATUS_CODE,
    CONTEXT_HEADERS,
    CONTEXT_HEADER_CLIENT_IP,
    CONTEXT_HEADER_USER_AGENT,
    CONTEXT_COOKIES,
    CONTEXT_BODY,

    CONTEXT_RATE_LIMIT_GROUP,
    CUSTOM_EVENT_NAME,

    FUNCTION_NAME,
    STACK_TRACE,

    PARAM_MATCHER_PARAM,
    PARAM_MATCHER_REGEX,

    OUTGOING_REQUEST_URL,
    OUTGOING_REQUEST_EFFECTIVE_URL,  // Effective URL after redirects (the final
                                     // URL were the request was actually made)
    OUTGOING_REQUEST_PORT,
    OUTGOING_REQUEST_RESOLVED_IP,
    OUTGOING_REQUEST_EFFECTIVE_URL_PORT,
    CMD,

    FILENAME,
    FILENAME2,

    SQL_QUERY,
    SQL_DIALECT,

    MODULE,

    CONTEXT_TRUST_PROXY,
    CONTEXT_SIDEQUEST_METHOD,
    CONTEXT_SIDEQUEST_BODY,

    MAX_CALLBACK_ID
};

// Go must release the owner after copying data, which can point inside the C++ string.
typedef struct {
    const char *data;
    int len;
    void *owner;
    void (*release)(void *);
} CallbackResult;

typedef CallbackResult (*ContextCallback)(int);

static CallbackResult call(ContextCallback callback, int callback_id) {
    return callback(callback_id);
}

static void releaseCallbackResult(CallbackResult result) {
    if (result.release) {
        result.release(result.owner);
    }
}
