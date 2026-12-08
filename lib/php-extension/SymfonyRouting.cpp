#include "Includes.h"

#if PHP_VERSION_ID >= 80200
extern "C" {
#include "Zend/zend_observer.h"
#include "ext/pcre/php_pcre.h"
#include "ext/standard/url.h"
}

namespace {
constexpr char urlMatcher[] = "Symfony\\Component\\Routing\\Matcher\\UrlMatcher";
constexpr char compiledMatcher[] = "Symfony\\Component\\Routing\\Matcher\\CompiledUrlMatcher";

bool isString(zval* value) {
    return value && Z_TYPE_P(value) == IS_STRING;
}

bool isArray(zval* value) {
    return value && Z_TYPE_P(value) == IS_ARRAY;
}

std::string asString(zval* value) {
    return std::string(Z_STRVAL_P(value), Z_STRLEN_P(value));
}

zval* local(zend_execute_data* frame, const char* name) {
    const auto& op = frame->func->op_array;
    for (int i = 0; i < op.last_var; ++i) {
        if (zend_string_equals_cstr(op.vars[i], name, strlen(name))) {
            zval* value = ZEND_CALL_VAR_NUM(frame, i);
            ZVAL_DEREF(value);
            return value;
        }
    }
    return nullptr;
}

zval* property(zval* object, const char* className, const char* name) {
    if (!object || Z_TYPE_P(object) != IS_OBJECT) {
        return nullptr;
    }
    for (auto ce = Z_OBJCE_P(object); ce; ce = ce->parent) {
        if (zend_string_equals_cstr(ce->name, className, strlen(className))) {
            auto info = static_cast<zend_property_info*>(zend_hash_str_find_ptr(&ce->properties_info, name, strlen(name)));
            if (info && !(info->flags & ZEND_ACC_STATIC) && IS_VALID_PROPERTY_OFFSET(info->offset)) {
                return OBJ_PROP(Z_OBJ_P(object), info->offset);
            }
            return nullptr;
        }
    }
    return nullptr;
}

std::string urlDecode(std::string path) {
    if (!path.empty()) {
        path.resize(php_raw_url_decode(&path[0], path.size()));
    }
    return path;
}

// A dispatcher may also match a subrequest or probe another URL in the same request.
bool isIncomingPath(zend_execute_data* frame, const std::string& path, std::string& prefix) {
    auto incoming = urlDecode(AIKIDO_GLOBAL(server).GetRoute());
    if (path == incoming) {
        return true;
    }
    auto context = property(&frame->This, urlMatcher, "context");
    auto base = property(context, "Symfony\\Component\\Routing\\RequestContext", "baseUrl");
    if (isString(base)) {
        prefix = urlDecode(asString(base));
        return prefix + path == incoming;
    }
    return false;
}

std::string capturedPath(zval* vars, zval* offsets, const std::string& subject, size_t pathStart) {
    std::string result;
    size_t cursor = pathStart;
    zend_ulong i;
    zval* name;
    ZEND_HASH_FOREACH_NUM_KEY_VAL(Z_ARRVAL_P(vars), i, name) {
        auto pair = zend_hash_index_find(Z_ARRVAL_P(offsets), i + 1);
        if (!pair) {
            continue;
        }
        if (!isString(name) || !isArray(pair)) {
            return "";
        }
        auto value = zend_hash_index_find(Z_ARRVAL_P(pair), 0);
        auto pos = zend_hash_index_find(Z_ARRVAL_P(pair), 1);
        if (!isString(value) || !pos || Z_TYPE_P(pos) != IS_LONG) {
            return "";
        }
        if (Z_LVAL_P(pos) < 0) {
            continue;
        }
        size_t offset = static_cast<size_t>(Z_LVAL_P(pos));
        size_t length = Z_STRLEN_P(value);
        if (offset > subject.size() || length > subject.size() - offset) {
            return "";
        }
        if (offset < pathStart && offset + length <= pathStart) {
            continue;
        }
        // Symfony's host lookahead can capture the entire path under the first
        // host variable's name. The next group supplies its actual value.
        if (i == 0 && pathStart && offset == pathStart && length == subject.size() - pathStart) {
            auto nextName = zend_hash_index_find(Z_ARRVAL_P(vars), 1);
            if (isString(nextName) && zend_string_equals(Z_STR_P(name), Z_STR_P(nextName))) {
                continue;
            }
        }
        if (offset < cursor) {
            return "";
        }
        result.append(subject, cursor, offset - cursor);
        result += "{" + asString(name) + "}";
        cursor = offset + length;
    } ZEND_HASH_FOREACH_END();
    return result.append(subject, cursor, std::string::npos);
}

std::string compiledPath(zend_execute_data* frame, const std::string& path) {
    auto vars = local(frame, "vars");
    auto regex = local(frame, "regex");
    if (!isString(regex)) {
        auto routes = property(&frame->This, compiledMatcher, "staticRoutes");
        auto key = local(frame, "trimmedPathinfo");
        return isArray(routes) && isString(key) && zend_hash_exists(Z_ARRVAL_P(routes), Z_STR_P(key)) ? path : "";
    }
    auto subject = local(frame, "matchedPathinfo");
    auto matches = local(frame, "matches");
    if (!isArray(vars) || !isString(subject) || !isArray(matches)) {
        return "";
    }
    auto input = asString(subject);
    if (input.size() < path.size() || input.compare(input.size() - path.size(), path.size(), path) != 0) {
        return "";
    }
    // The warmed matcher has capture names but no Route objects. Offsets distinguish
    // a captured value from identical text in a static segment or in the hostname.
    const auto previousError = PCRE_G(error_code);
    auto pattern = pcre_get_compiled_regex_cache(Z_STR_P(regex));
    zval matched, offsets;
    ZVAL_UNDEF(&offsets);
    constexpr zend_long offsetCapture = 256; // PHP's PREG_OFFSET_CAPTURE
    if (pattern) {
#if PHP_VERSION_ID >= 80400
        php_pcre_match_impl(pattern, Z_STR_P(subject), &matched, &offsets, false, offsetCapture, 0);
#else
        php_pcre_match_impl(pattern, Z_STR_P(subject), &matched, &offsets, 0, 1, offsetCapture, 0);
#endif
    }
    PCRE_G(error_code) = previousError;
    std::string result;
    if (isArray(&offsets)) {
        auto expected = zend_hash_str_find(Z_ARRVAL_P(matches), ZEND_STRL("MARK"));
        auto actual = zend_hash_str_find(Z_ARRVAL(offsets), ZEND_STRL("MARK"));
        if (isString(expected) && isString(actual) && zend_string_equals(Z_STR_P(expected), Z_STR_P(actual))) {
            result = capturedPath(vars, &offsets, input, input.size() - path.size());
        }
    }
    zval_ptr_dtor(&offsets);
    return result;
}

void onMatch(zend_execute_data* frame, zval* result) {
    auto& processor = AIKIDO_GLOBAL(requestProcessorInstance);
    auto& cache = AIKIDO_GLOBAL(requestCache);
    if (!isArray(result) || !zend_hash_str_exists(Z_ARRVAL_P(result), ZEND_STRL("_route")) ||
        !processor.IsRequestInitialized() || IsAikidoDisabledOrBypassed() || cache.hasSymfonyRoute) {
        return;
    }
    auto path = local(frame, "pathinfo");
    if (!isString(path)) {
        return;
    }
    auto matchedPath = asString(path);
    std::string prefix;
    if (!isIncomingPath(frame, matchedPath, prefix)) {
        return;
    }
    std::string route;
    if (zend_string_equals_literal(frame->func->common.function_name, "matchCollection")) {
        auto configuredPath = property(local(frame, "route"), "Symfony\\Component\\Routing\\Route", "path");
        if (isString(configuredPath)) {
            route = asString(configuredPath);
        }
    } else {
        route = compiledPath(frame, matchedPath);
    }
    if (!route.empty()) {
        route = prefix + route;
        cache.hasSymfonyRoute = processor.SetRouteTemplate(GoCreateString(route));
    }
}

zend_observer_fcall_handlers matcherHandlers(zend_execute_data* frame) {
    const auto& fn = frame->func->common;
    if (frame->func->type == ZEND_USER_FUNCTION && fn.scope && fn.function_name &&
        ((zend_string_equals_literal(fn.function_name, "matchCollection") && zend_string_equals_cstr(fn.scope->name, urlMatcher, sizeof(urlMatcher) - 1)) ||
         (zend_string_equals_literal(fn.function_name, "doMatch") && zend_string_equals_cstr(fn.scope->name, compiledMatcher, sizeof(compiledMatcher) - 1)))) {
        return {nullptr, onMatch};
    }
    return {nullptr, nullptr};
}
}
#endif

void ObserveSymfonyRouting() {
#if PHP_VERSION_ID >= 80200
    if (AIKIDO_GLOBAL(sapi_name) != "cli") {
        zend_observer_fcall_register(matcherHandlers);
    }
#endif
}
