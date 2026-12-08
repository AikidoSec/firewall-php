#include "Includes.h"

#if PHP_VERSION_ID >= 80200
extern "C" {
#include "Zend/zend_observer.h"
#include "ext/pcre/php_pcre.h"
}

namespace {
constexpr char urlMatcher[] = "Symfony\\Component\\Routing\\Matcher\\UrlMatcher";
constexpr char compiledMatcher[] = "Symfony\\Component\\Routing\\Matcher\\CompiledUrlMatcher";

zval* local(zend_execute_data* frame, const char* name, int type) {
    const auto& op = frame->func->op_array;
    for (int i = 0; i < op.last_var; ++i) {
        if (zend_string_equals_cstr(op.vars[i], name, strlen(name))) {
            zval* value = ZEND_CALL_VAR_NUM(frame, i);
            ZVAL_DEREF(value);
            return Z_TYPE_P(value) == type ? value : nullptr;
        }
    }
    return nullptr;
}

zval* property(zval* object, const char* className, const char* name) {
    if (object && Z_TYPE_P(object) == IS_OBJECT) {
        for (auto ce = Z_OBJCE_P(object); ce; ce = ce->parent) {
            if (zend_string_equals_cstr(ce->name, className, strlen(className))) {
                auto info = static_cast<zend_property_info*>(zend_hash_str_find_ptr(&ce->properties_info, name, strlen(name)));
                if (info && !(info->flags & ZEND_ACC_STATIC) && IS_VALID_PROPERTY_OFFSET(info->offset)) {
                    return OBJ_PROP(Z_OBJ_P(object), info->offset);
                }
                break;
            }
        }
    }
    return nullptr;
}

GoString phpString(zval* value) {
    if (!value || Z_TYPE_P(value) != IS_STRING) {
        return {};
    }
    return {Z_STRVAL_P(value), static_cast<ptrdiff_t>(Z_STRLEN_P(value))};
}

// A warmed Symfony matcher keeps capture names but only PHP's regex engine knows their byte offsets.
bool readCaptures(zval* regex, zval* subject, zval* vars, zval* matches, std::vector<SymfonyRouteCapture>& groups) {
    if (!subject || !vars || !matches) {
        return false;
    }
    auto expected = zend_hash_str_find(Z_ARRVAL_P(matches), ZEND_STRL("MARK"));
    auto previousError = PCRE_G(error_code);
    auto pattern = pcre_get_compiled_regex_cache(Z_STR_P(regex));
    zval result, offsets;
    ZVAL_UNDEF(&offsets);
    constexpr zend_long offsetCapture = 256; // PHP's PREG_OFFSET_CAPTURE
    if (pattern) {
#if PHP_VERSION_ID >= 80400
        php_pcre_match_impl(pattern, Z_STR_P(subject), &result, &offsets, false, offsetCapture, 0);
#else
        php_pcre_match_impl(pattern, Z_STR_P(subject), &result, &offsets, 0, 1, offsetCapture, 0);
#endif
    }
    PCRE_G(error_code) = previousError;
    auto actual = Z_TYPE(offsets) == IS_ARRAY ? zend_hash_str_find(Z_ARRVAL(offsets), ZEND_STRL("MARK")) : nullptr;
    bool ok = expected && Z_TYPE_P(expected) == IS_STRING && actual && Z_TYPE_P(actual) == IS_STRING &&
              zend_string_equals(Z_STR_P(expected), Z_STR_P(actual));
    if (ok) {
        zend_ulong i;
        zval* name;
        ZEND_HASH_FOREACH_NUM_KEY_VAL(Z_ARRVAL_P(vars), i, name) {
            auto pair = zend_hash_index_find(Z_ARRVAL(offsets), i + 1);
            if (!pair) {
                continue;
            }
            auto value = Z_TYPE_P(pair) == IS_ARRAY ? zend_hash_index_find(Z_ARRVAL_P(pair), 0) : nullptr;
            auto pos = Z_TYPE_P(pair) == IS_ARRAY ? zend_hash_index_find(Z_ARRVAL_P(pair), 1) : nullptr;
            if (Z_TYPE_P(name) != IS_STRING || !value || Z_TYPE_P(value) != IS_STRING || !pos || Z_TYPE_P(pos) != IS_LONG) {
                ok = false;
                break;
            }
            groups.push_back({Z_STRVAL_P(name), Z_LVAL_P(pos), Z_STRLEN_P(value)});
        } ZEND_HASH_FOREACH_END();
    }
    zval_ptr_dtor(&offsets);
    return ok;
}

void onMatch(zend_execute_data* frame, zval* result) {
    auto& processor = AIKIDO_GLOBAL(requestProcessorInstance);
    auto& cache = AIKIDO_GLOBAL(requestCache);
    if (!result || Z_TYPE_P(result) != IS_ARRAY || !zend_hash_str_exists(Z_ARRVAL_P(result), ZEND_STRL("_route")) ||
        cache.hasSymfonyRoute || !processor.IsRequestInitialized() || IsAikidoDisabledOrBypassed()) {
        return;
    }
    auto path = local(frame, "pathinfo", IS_STRING);
    auto context = property(&frame->This, urlMatcher, "context");
    auto base = property(context, "Symfony\\Component\\Routing\\RequestContext", "baseUrl");
    zval *route = nullptr, *subject = nullptr;
    std::vector<SymfonyRouteCapture> groups;
    if (zend_string_equals_literal(frame->func->common.function_name, "matchCollection")) {
        route = property(local(frame, "route", IS_OBJECT), "Symfony\\Component\\Routing\\Route", "path");
    } else if (auto regex = local(frame, "regex", IS_STRING)) {
        subject = local(frame, "matchedPathinfo", IS_STRING);
        if (!readCaptures(regex, subject, local(frame, "vars", IS_ARRAY), local(frame, "matches", IS_ARRAY), groups)) {
            return;
        }
    } else {
        auto routes = property(&frame->This, compiledMatcher, "staticRoutes");
        auto key = local(frame, "trimmedPathinfo", IS_STRING);
        if (!routes || Z_TYPE_P(routes) != IS_ARRAY || !key || !zend_hash_exists(Z_ARRVAL_P(routes), Z_STR_P(key))) {
            return;
        }
        route = key;
    }
    cache.hasSymfonyRoute = processor.SymfonyMatch(phpString(path), phpString(base), phpString(route), phpString(subject), groups);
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
