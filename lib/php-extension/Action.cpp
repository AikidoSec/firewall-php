#include "Includes.h"
extern "C" {
#include "ext/standard/base64.h"
}

static ACTION_STATUS serveSidequest(const json& event) {
    std::string encoded = event.at("bodyBase64");
    zend_string *body = php_base64_decode_ex(reinterpret_cast<const unsigned char*>(encoded.data()), encoded.size(), true);
    if (!body) {
        return CONTINUE;
    }
    for (const auto& header : event.at("headers").items()) {
        CallPhpFunctionWithOneParam("header", header.key() + ": " + header.value().get<std::string>());
    }
    CallPhpFunctionWithOneParam("http_response_code", event.at("status").get<int>());
    if (ZSTR_LEN(body)) {
        CallPhpFunctionWithOneParam("header", "Content-Length: " + std::to_string(ZSTR_LEN(body)));
        PHPWRITE(ZSTR_VAL(body), ZSTR_LEN(body));
    }
    zend_string_release(body);
    AIKIDO_GLOBAL(requestCache).servedSidequest = true;
    return EXIT;
}

ACTION_STATUS Action::executeThrow(json &event) {
    int _code = event["code"].get<int>();
    std::string _message = event["message"].get<std::string>();
    
    // Set response code BEFORE throwing: exception triggers header flush which reads http_response_code from SAPI.
    // http_response_code() → zend_throw_exception() → zend_exception_error() → 
    // sapi_send_headers() → frankenphp_send_headers() reads SG(sapi_headers).http_response_code
    // This works for both standard and frankenphp.
    CallPhpFunctionWithOneParam("http_response_code", _code);
    zend_throw_exception(GetFirewallDefaultExceptionCe(), _message.c_str(), _code);

    return BLOCK;
}

ACTION_STATUS Action::executeExit(json &event) {
    int _response_code = event["response_code"].get<int>();
    std::string _message = event["message"].get<std::string>();

    // CallPhpFunction("ob_clean");
    CallPhpFunction("header_remove");
    CallPhpFunctionWithOneParam("http_response_code", _response_code);
    CallPhpFunctionWithOneParam("header", "Content-Type: text/plain");
    CallPhpEcho(_message);
    CallPhpExit();
    return EXIT;
}

ACTION_STATUS Action::executeStore(json &event) {
    block = true;
    type = event["type"];
    trigger = event["trigger"];
    description = event["description"];
    retryAfter = event.value("retry_after", zend_long{0});
    if (trigger == "ip") {
        ip = event["ip"];
    }
    if (trigger == "user-agent") {
        userAgent = event["user-agent"];
    }
    return CONTINUE;
}

ACTION_STATUS Action::executeWhitelist(json &event) {
    whitelisted = true;
    type = event["type"];
    trigger = event["trigger"];
    description = event["description"];
    if (trigger == "ip") {
        ip = event["ip"];
    }
    return CONTINUE;
}

ACTION_STATUS Action::executeBypassIp(json &event) {
    AIKIDO_GLOBAL(isIpBypassed) = true;
    return CONTINUE;
}

ACTION_STATUS Action::executeWarningMessage(json &event) {
    std::string message = event["message"];
    php_printf("%s\n", message.c_str());
    return WARNING_MESSAGE;
}

ACTION_STATUS Action::Execute(std::string &event) {
    if (event.empty()) {
        return CONTINUE;
    }

    json eventJson = json::parse(event);
    if (eventJson.empty()) {
        return CONTINUE;
    }
    std::string actionType = eventJson["action"];

    const bool isOutboundBlock = actionType == "block_outbound";
    const bool isThrowAction = actionType == "throw";
    const bool isBlockingEnabled =
        AIKIDO_GLOBAL(requestProcessorInstance).IsBlockingEnabled();

    if (isOutboundBlock || (isThrowAction && isBlockingEnabled)) {
        return executeThrow(eventJson);
    } else if (actionType == "exit") {
        return executeExit(eventJson);
    } else if (actionType == "sidequest") {
        return serveSidequest(eventJson);
    } else if (actionType == "store") {
        return executeStore(eventJson);
    } else if (actionType == "warning_message") {
        return executeWarningMessage(eventJson);
    } else if (actionType == "bypassIp") {
        return executeBypassIp(eventJson);
    } else if (actionType == "whitelisted") {
        return executeWhitelist(eventJson);
    }
    return CONTINUE;
}

bool Action::IsDetection(std::string &event) {
    return !event.empty();
}

void Action::Reset() {
    block = false;
    whitelisted = false;
    type = "";
    trigger = "";
    description = "";
    ip = "";
    userAgent = "";
    retryAfter = 0;
}

bool Action::Exit() {
    return exit;
}

bool Action::Block() {
    return block;
}

bool Action::Whitelisted() {
    return whitelisted;
}

char *Action::Type() {
    return (char *)type.c_str();
}

char *Action::Trigger() {
    return (char *)trigger.c_str();
}

char *Action::Description() {
    return (char *)description.c_str();
}

char *Action::Ip() {
    return (char *)ip.c_str();
}

char *Action::UserAgent() {
    return (char *)userAgent.c_str();
}

zend_long Action::RetryAfter() {
    return retryAfter;
}
