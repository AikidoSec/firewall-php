#include "Includes.h"

std::string ToLowercase(const std::string& str) {
    std::string result = str;
    std::transform(result.begin(), result.end(), result.begin(), [](unsigned char c) { return std::tolower(c); });
    return result;
}

std::string ToUppercase(const std::string& str) {
    std::string result = str;
    std::transform(result.begin(), result.end(), result.begin(), [](unsigned char c) { return std::toupper(c); });
    return result;
}

std::string GetRandomNumber() {
    std::random_device rd;
    std::mt19937 gen(rd());
    std::uniform_int_distribution<> dis(100000, 999999);
    return std::to_string(int(dis(gen)));
}

std::string GetTime() {
    std::time_t current_time = std::time(nullptr);
    char time_str[20];
    std::strftime(time_str, sizeof(time_str), "%H:%M:%S", std::localtime(&current_time));
    return time_str;
}

std::string GetDateTime() {
    std::time_t current_time = std::time(nullptr);
    char time_str[20];
    std::strftime(time_str, sizeof(time_str), "%Y%m%d%H%M%S", std::localtime(&current_time));
    return time_str;
}

uint64_t GetThreadID() {
    return (uint64_t)syscall(SYS_gettid);
}
const char* GetEventName(EVENT_ID event) {
    switch (event) {
        case EVENT_PRE_REQUEST:
            return "PreRequest";
        case EVENT_POST_REQUEST:
            return "PostRequest";
        case EVENT_TRACK:
            return "Track";
        case EVENT_GET_AUTO_BLOCKING_STATUS:
            return "GetAutoBlockingStatus";
        case EVENT_WORKER_SIDEQUEST:
            return "WorkerSidequest";
        case EVENT_GET_BLOCKING_STATUS:
            return "GetBlockingStatus";
        case EVENT_GET_WHITELISTED_STATUS:
            return "GetWhitelistedStatus";
        case EVENT_GET_IS_IP_BYPASSED:
            return "GetIsIpBypassed";
        case EVENT_PRE_OUTGOING_REQUEST:
            return "PreOutgoingRequest";
        case EVENT_POST_OUTGOING_REQUEST:
            return "PostOutgoingRequest";
        case EVENT_PRE_SHELL_EXECUTED:
            return "PreShellExecuted";
        case EVENT_PRE_PATH_ACCESSED:
            return "PrePathAccessed";
        case EVENT_PRE_SQL_QUERY_EXECUTED:
            return "PreSqlQueryExecuted";
    }
    return "Unknown";
}

std::string NormalizeAndDumpJson(const json& jsonObj) {
    // Remove invalid UTF8 characters (normalize)
    // https://json.nlohmann.me/api/basic_json/dump/
    return jsonObj.dump(-1, ' ', false, json::error_handler_t::ignore);
}

static json ZvalToJsonValue(zval* val, int depth) {
    const int MAX_DEPTH = 20;
    if (!val || depth > MAX_DEPTH) {
        return nullptr;
    }

    if (Z_TYPE_P(val) == IS_REFERENCE) {
        val = Z_REFVAL_P(val);
    }

    if (Z_TYPE_P(val) == IS_STRING) {
        return std::string(Z_STRVAL_P(val), Z_STRLEN_P(val));
    }

    if (Z_TYPE_P(val) == IS_ARRAY) {
        json result = json::object();
        zend_string* str_key;
        zend_ulong num_key;
        zval* v;
        ZEND_HASH_FOREACH_KEY_VAL(Z_ARRVAL_P(val), num_key, str_key, v) {
            if (str_key) {
                result[std::string(ZSTR_VAL(str_key), ZSTR_LEN(str_key))] = ZvalToJsonValue(v, depth + 1);
            } else {
                result[std::to_string(num_key)] = ZvalToJsonValue(v, depth + 1);
            }
        }
        ZEND_HASH_FOREACH_END();
        return result;
    }

    return nullptr;
}

std::string ArrayToJson(zval* array) {
    if (!array || Z_TYPE_P(array) != IS_ARRAY) {
        return "";
    }

    json query_json = json::object();
    zend_string* key;
    zend_ulong num_key;
    zval* val;
    ZEND_HASH_FOREACH_KEY_VAL(Z_ARRVAL_P(array), num_key, key, val) {
        if (key) {
            query_json[std::string(ZSTR_VAL(key), ZSTR_LEN(key))] = ZvalToJsonValue(val, 1);
        } else {
            query_json[std::to_string(num_key)] = ZvalToJsonValue(val, 1);
        }
    }
    ZEND_HASH_FOREACH_END();

    return NormalizeAndDumpJson(query_json);
}

static std::string NormalizePdoSqlDialect(const std::string& dialect) {
    if (dialect == "pgsql") {
        return "postgres";
    }
    return dialect;
}

std::string GetSqlDialectFromPdo(zval *pdo_object) {
    if (!pdo_object) {
        return "unknown";
    }

    zval retval;
    std::string result = "unknown";
    if (CallPhpFunctionWithOneParam("getAttribute", PDO_ATTR_DRIVER_NAME, &retval, pdo_object)) {
        if (Z_TYPE(retval) == IS_STRING) {
            result = NormalizePdoSqlDialect(Z_STRVAL(retval));
        }
    }
    zval_ptr_dtor(&retval);
    return result;
}

#if PHP_VERSION_ID >= 80500
std::string GetSqlDialectFromPdo(zend_object *pdo_object) {
    if (!pdo_object) {
        return "unknown";
    }

    zval pdo_object_zval;
    ZVAL_OBJ(&pdo_object_zval, pdo_object);
    return GetSqlDialectFromPdo(&pdo_object_zval);
}
#endif

bool StartsWith(const std::string& str, const std::string& prefix, bool caseSensitive) {
    std::string strToCompare = str;
    std::string prefixToCompare = prefix;
    if (!caseSensitive) {
        strToCompare = ToLowercase(str);
        prefixToCompare = ToLowercase(prefix);
    }
    return strToCompare.size() >= prefixToCompare.size() && strToCompare.compare(0, prefixToCompare.length(), prefixToCompare) == 0;
}

json CallPhpFunctionParseUrl(const std::string& url) {
    if (url.empty()) {
        return json();
    }

    zval retval;
    json result_json;
    if (CallPhpFunctionWithOneParam("parse_url", url, &retval)) {
        if (Z_TYPE(retval) == IS_ARRAY) {
            zval* host = zend_hash_str_find(Z_ARRVAL(retval), "host", sizeof("host") - 1);
            if (host && Z_TYPE_P(host) == IS_STRING) {
                result_json["host"] = Z_STRVAL_P(host);
            }
           
            zval* port = zend_hash_str_find(Z_ARRVAL(retval), "port", sizeof("port") - 1);
            if (port && Z_TYPE_P(port) == IS_LONG) {
                result_json["port"] = Z_LVAL_P(port);
            } else {
                zval* scheme = zend_hash_str_find(Z_ARRVAL(retval), "scheme", sizeof("scheme") - 1);
                if (scheme && Z_TYPE_P(scheme) == IS_STRING) {
                    if (strcmp(Z_STRVAL_P(scheme), "https") == 0) {
                        result_json["port"] = 443;
                    } 
                    else if (strcmp(Z_STRVAL_P(scheme), "http") == 0) {
                        result_json["port"] = 80;
                    } 
                    else {
                        result_json["port"] = 0;
                    }
                }
            }
        }
    }
    zval_ptr_dtor(&retval);
    return result_json;
}

std::string AnonymizeToken(const std::string& str) {
    return str.length() > 4 ? "AIK_RUNTIME_***" + str.substr(str.length() - 4) : "AIK_RUNTIME_***";
}

std::string ExtractRegionFromToken(const std::string& token) {
    const std::string prefix = "AIK_RUNTIME_";
    if (token.empty() || !StartsWith(token, prefix)) {
        return "EU";
    }

    std::string tokenWithoutPrefix = token.substr(prefix.length());

    std::vector<std::string> parts;
    size_t start = 0;
    size_t sepPos;
    while ((sepPos = tokenWithoutPrefix.find('_', start)) != std::string::npos) {
        parts.push_back(tokenWithoutPrefix.substr(start, sepPos - start));
        start = sepPos + 1;
    }
    parts.push_back(tokenWithoutPrefix.substr(start));

    // New format: AIK_RUNTIME_{sys_group_id}_{service_id}_{region}_{random}
    // Old format: AIK_RUNTIME_{sys_group_id}_{service_id}_{random}
    if (parts.size() == 4) {
        return parts[2];
    }

    return "EU";
}

std::string GetGuardEndpointForRegion(const std::string& region) {
    if (region == "US") {
        return "https://guard.us.aikido.dev/";
    }
    if (region == "ME") {
        return "https://guard.me.aikido.dev/";
    }
    if (region == "AU") {
        return "https://guard.au.aikido.dev/";
    }
    return "https://guard.aikido.dev/";
}

bool FileExists(const std::string& filePath) {
    struct stat buffer;
    if (stat(filePath.c_str(), &buffer) == 0) {
        return true;
    }
    return false;
}

bool RemoveFile(const std::string& filePath) {
    if (unlink(filePath.c_str()) == 0) {
        return true;
    }
    return false;
}


std::string GetStackTrace() {
#if PHP_VERSION_ID >= 80100
    // Check if there's an active execution context
    if (!EG(current_execute_data)) {
        return "";
    }

    zval trace;
    zend_fetch_debug_backtrace(&trace, 0, DEBUG_BACKTRACE_IGNORE_ARGS, 0);

    if (Z_TYPE(trace) != IS_ARRAY) {
        zval_ptr_dtor(&trace);
        return "";
    }

    zend_string *trace_string = zend_trace_to_string(Z_ARRVAL(trace), true);

    std::string result;
    if (trace_string) {
        result = std::string(ZSTR_VAL(trace_string), ZSTR_LEN(trace_string));
        zend_string_release(trace_string);
    }

    zval_ptr_dtor(&trace);
    return result;
#else
    return "";
#endif
}

zend_class_entry* GetFirewallDefaultExceptionCe() {
#if PHP_VERSION_ID >= 80500
    // PHP 8.5+: zend_exception_get_default() removed
    return zend_ce_exception;
#else
    // PHP < 8.5
    return zend_exception_get_default();
#endif
}
