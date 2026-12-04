#include "Includes.h"

#include <algorithm>
#include <memory>

#define GET_SERVER_VAR() \
    zval* serverVars = this->GetServerVar(); \
    if (!serverVars) { \
        return ""; \
    }

/* Always load the current "_SERVER" variable from PHP, 
so we make sure it's always available and it's the correct one */
zval* Server::GetServerVar() {
    /* Guarantee that "_SERVER" PHP global variable is initialized for the current request */
    if (!zend_is_auto_global_str(ZEND_STRL("_SERVER"))) {
        AIKIDO_LOG_WARN("'_SERVER' autoglobal is not initialized!");
        return nullptr;
    }

    /* Make sure that "_SERVER" PHP global variable is an array */
    if (Z_TYPE(PG(http_globals)[TRACK_VARS_SERVER]) != IS_ARRAY) {
        return nullptr;
    }

    /* Get the "_SERVER" PHP global variable */
        return &PG(http_globals)[TRACK_VARS_SERVER];
}

std::string Server::GetVar(const char* var) {
    GET_SERVER_VAR();
    zval* data = zend_hash_str_find(Z_ARRVAL_P(serverVars), var, strlen(var));
    if (!data || Z_TYPE_P(data) != IS_STRING) {
        return "";
    }
    return std::string(Z_STRVAL_P(data), Z_STRLEN_P(data));
}

std::string Server::GetHeader(const std::string& name) {
    std::string serverVar = "HTTP_" + ToUppercase(name);
    std::replace(serverVar.begin(), serverVar.end(), '-', '_');
    return GetVar(serverVar.c_str());
}

// Return the method from the query param _method (_GET["_method"])
std::string Server::GetMethodFromQuery() {
    zval *get_array;
    get_array = zend_hash_str_find(&EG(symbol_table), "_GET", sizeof("_GET") - 1);
    if (!get_array || Z_TYPE_P(get_array) != IS_ARRAY) {
        return "";
    }

    zval* query_method = zend_hash_str_find(Z_ARRVAL_P(get_array), "_method", sizeof("_method") - 1);
    if (!query_method) {
        return "";
    }
    if (Z_TYPE_P(query_method) != IS_STRING) {
        return "";
    }
    std::string query_method_str(Z_STRVAL_P(query_method), Z_STRLEN_P(query_method));
    return ToUppercase(query_method_str);
}
 
// For frameworks like Symfony, Laravel, method override is supported using X-HTTP-METHOD-OVERRIDE or _method query param
// https://github.com/symfony/symfony/blob/b8eaa4be31f2159918e79e5694bc9ff241e0d692/src/Symfony/Component/HttpFoundation/Request.php#L1169-L1215
std::string Server::GetMethod() {
    std::string method = ToUppercase(this->GetVar("REQUEST_METHOD"));
    
    if (method != "POST") {
        return method;
    }

    std::string overrideMethod = ToUppercase(this->GetVar("HTTP_X_HTTP_METHOD_OVERRIDE"));
    if (overrideMethod.empty()) {
        overrideMethod = this->GetMethodFromQuery();
    }

    if (overrideMethod.empty() || !UsesSymfonyHttpFoundation()) {
        return method;
    }

    return overrideMethod;
}

std::string Server::GetRoute() {
    std::string route = this->GetVar("REQUEST_URI");
    size_t pos = route.find("?");
    if (pos != std::string::npos) {
        route = route.substr(0, pos);
    }
    return route;
}

std::string Server::GetStatusCode() {
    return std::to_string(SG(sapi_headers).http_response_code);
}

std::string Server::GetUrl() {
    return (IsHttps() ? "https://" : "http://") + GetVar("HTTP_HOST") + GetVar("REQUEST_URI");
}

std::string Server::GetPost() {
    zval *post_array;
    post_array = zend_hash_str_find(&EG(symbol_table), "_POST", sizeof("_POST") - 1);
    if (!post_array) {
        return "";
    }

    return ArrayToJson(post_array);
}

std::string Server::GetBody() {
    // for application/x-www-form-urlencoded or multipart/form-data, _POST is used
    if(!strncasecmp(GetVar("CONTENT_TYPE").c_str(), "application/x-www-form-urlencoded", strlen("application/x-www-form-urlencoded"))
     || !strncasecmp(GetVar("CONTENT_TYPE").c_str(), "multipart/form-data", strlen("multipart/form-data"))) {
        return this->GetPost();
    }

    constexpr int maxRawBodyBytes = 50 * 1024 * 1024;
    if (SG(read_post_bytes) > maxRawBodyBytes) {
        return "";
    }

    auto closeStream = [](php_stream* stream) { php_stream_close(stream); };
    std::unique_ptr<php_stream, decltype(closeStream)> stream(
        php_stream_open_wrapper("php://input", "rb", REPORT_ERRORS, NULL), closeStream);
    if (!stream) {
        return "";
    }

    std::string result;
    result.reserve(SG(read_post_bytes));
    char buffer[8192];
    while (result.size() < maxRawBodyBytes) {
        const size_t remaining = maxRawBodyBytes - result.size();
        const ssize_t count = php_stream_read(stream.get(), buffer, std::min(sizeof(buffer), remaining));
        if (count <= 0) {
            return result;
        }
        result.append(buffer, static_cast<size_t>(count));
    }
    // At the limit, use PHP's end-of-body state to avoid reading another byte or inspecting a partial body.
    if (!SG(post_read) || SG(read_post_bytes) != maxRawBodyBytes) {
        return "";
    }
    return result;
}

/**
 * Converts the current HTTP query parameters (_GET) into a JSON-formatted string.
 *
 * This function retrieves the query parameters from the `_GET` global array in PHP 
 * and constructs a JSON object representation of the parameters. It supports both 
 * scalar values (e.g., "key=value") and array values (e.g., "key[]=value1&key[]=value2").
 * This function is implemented by just accessing the query that is already parsed by PHP.
 * In this way, we interpret the query in the exact same way that the PHP app receives 
 * the query params.
*/
std::string Server::GetQuery() {
    zval *get_array;
    get_array = zend_hash_str_find(&EG(symbol_table), "_GET", sizeof("_GET") - 1);
    if (!get_array) {
        return "";
    }

    return ArrayToJson(get_array);
}

std::string Server::GetHeaders() {
    GET_SERVER_VAR();
    std::map<std::string, std::string> headers;
    zend_string* key;
    zval* val;
    ZEND_HASH_FOREACH_STR_KEY_VAL(Z_ARRVAL_P(serverVars), key, val) {
        if (key && Z_TYPE_P(val) == IS_STRING) {
            std::string header_name(ZSTR_VAL(key), ZSTR_LEN(key));
            std::string http_header_key;
            std::string http_header_value(Z_STRVAL_P(val), Z_STRLEN_P(val));

            if (header_name.find("HTTP_") == 0) {
                http_header_key = header_name.substr(5);
            } else if (header_name == "CONTENT_TYPE" || header_name == "CONTENT_LENGTH" || header_name == "AUTHORIZATION") {
                http_header_key = header_name;
            }

            if (!http_header_key.empty()) {
                std::transform(http_header_key.begin(), http_header_key.end(), http_header_key.begin(), ::tolower);
                headers[http_header_key] = http_header_value;
            }
        }
    }
    ZEND_HASH_FOREACH_END();

    json headers_json;
    for (std::map<std::string, std::string>::const_iterator it = headers.begin(); it != headers.end(); ++it) {
        headers_json[it->first] = it->second;
    }
    return NormalizeAndDumpJson(headers_json);
}

bool Server::IsHttps() {
    return GetVar("HTTPS") != "" ? true : false;
}
