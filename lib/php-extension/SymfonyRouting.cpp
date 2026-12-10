#include "Includes.h"

#if PHP_VERSION_ID >= 80200
extern "C" {
#include "Zend/zend_observer.h"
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

zval* entry(zval* array, zend_ulong index) {
    return array && Z_TYPE_P(array) == IS_ARRAY ? zend_hash_index_find(Z_ARRVAL_P(array), index) : nullptr;
}

std::string templateKey(zend_string* name, zval* locale = nullptr) {
    std::string key(ZSTR_VAL(name), ZSTR_LEN(name));
    if (locale && Z_TYPE_P(locale) == IS_STRING) {
        key.push_back('\0');
        key.append(Z_STRVAL_P(locale), Z_STRLEN_P(locale));
    }
    return key;
}

// Symfony only indexes dynamic routes by integer regex marks. Its dumper serializes
// seven fields per row, so this extra row survives a cache rebuild without entering a match.
constexpr char templateTable[] = "aikido.route_templates";

void cacheTemplates(zend_execute_data* frame, zval* result) {
    auto dynamic = entry(result, 3);
    auto collection = property(&frame->This, "Symfony\\Component\\Routing\\Matcher\\Dumper\\MatcherDumper", "routes");
    auto routes = property(collection, "Symfony\\Component\\Routing\\RouteCollection", "routes");
    if (!dynamic || Z_TYPE_P(dynamic) != IS_ARRAY || !routes || Z_TYPE_P(routes) != IS_ARRAY) {
        return;
    }
    zval templates, row, bucket;
    array_init(&templates);
    zend_string* name;
    zend_ulong index;
    zval* route;
    ZEND_HASH_FOREACH_KEY_VAL(Z_ARRVAL_P(routes), index, name, route) {
        auto path = property(route, "Symfony\\Component\\Routing\\Route", "path");
        auto defaults = property(route, "Symfony\\Component\\Routing\\Route", "defaults");
        if (!path || Z_TYPE_P(path) != IS_STRING || !defaults || Z_TYPE_P(defaults) != IS_ARRAY) {
            continue;
        }
        auto canonical = zend_hash_str_find(Z_ARRVAL_P(defaults), ZEND_STRL("_canonical_route"));
        std::string key;
        if (canonical && Z_TYPE_P(canonical) == IS_STRING) {
            key = templateKey(Z_STR_P(canonical), zend_hash_str_find(Z_ARRVAL_P(defaults), ZEND_STRL("_locale")));
        } else {
            key = name ? templateKey(name) : std::to_string(static_cast<zend_long>(index));
        }
        auto previous = zend_symtable_str_find(Z_ARRVAL(templates), key.data(), key.size());
        if (!previous) {
            Z_TRY_ADDREF_P(path);
            zend_symtable_str_update(Z_ARRVAL(templates), key.data(), key.size(), path);
        } else if (Z_TYPE_P(previous) == IS_STRING && !zend_string_equals(Z_STR_P(previous), Z_STR_P(path))) {
            zval_ptr_dtor(previous);
            ZVAL_NULL(previous);
        }
    } ZEND_HASH_FOREACH_END();
    array_init(&row);
    add_next_index_zval(&row, &templates);
    for (int i = 1; i < 7; ++i) {
        add_next_index_null(&row);
    }
    array_init(&bucket);
    add_next_index_zval(&bucket, &row);
    SEPARATE_ARRAY(result);
    dynamic = entry(result, 3);
    SEPARATE_ARRAY(dynamic);
    zend_hash_str_update(Z_ARRVAL_P(dynamic), ZEND_STRL(templateTable), &bucket);
}

zval* cachedTemplate(zend_execute_data* frame, zval* attributes, zend_string* name) {
    auto dynamic = property(&frame->This, compiledMatcher, "dynamicRoutes");
    auto bucket = dynamic && Z_TYPE_P(dynamic) == IS_ARRAY ? zend_hash_str_find(Z_ARRVAL_P(dynamic), ZEND_STRL(templateTable)) : nullptr;
    auto templates = entry(entry(bucket, 0), 0);
    if (!templates || Z_TYPE_P(templates) != IS_ARRAY) {
        return nullptr;
    }
    auto key = templateKey(name, zend_hash_str_find(Z_ARRVAL_P(attributes), ZEND_STRL("_locale")));
    auto path = zend_symtable_str_find(Z_ARRVAL_P(templates), key.data(), key.size());
    return path ? path : zend_symtable_find(Z_ARRVAL_P(templates), name);
}

void onMatch(zend_execute_data* frame, zval* result) {
    auto& processor = AIKIDO_GLOBAL(requestProcessorInstance);
    auto& cache = AIKIDO_GLOBAL(requestCache);
    if (!result || Z_TYPE_P(result) != IS_ARRAY || cache.hasSymfonyRoute || !processor.IsRequestInitialized() || IsAikidoDisabledOrBypassed()) {
        return;
    }
    auto path = local(frame, "pathinfo", IS_STRING);
    auto context = property(&frame->This, urlMatcher, "context");
    auto base = property(context, "Symfony\\Component\\Routing\\RequestContext", "baseUrl");
    auto name = zend_hash_str_find(Z_ARRVAL_P(result), ZEND_STRL("_route"));
    if (!name || Z_TYPE_P(name) != IS_STRING) {
        return;
    }
    auto route = zend_string_equals_literal(frame->func->common.function_name, "matchCollection")
        ? property(local(frame, "route", IS_OBJECT), "Symfony\\Component\\Routing\\Route", "path")
        : cachedTemplate(frame, result, Z_STR_P(name));
    if (route && Z_TYPE_P(route) == IS_STRING) {
        cache.hasSymfonyRoute = processor.SymfonyMatch(phpString(path), phpString(base), phpString(route));
    }
}

zend_observer_fcall_handlers matcherHandlers(zend_execute_data* frame) {
    const auto& fn = frame->func->common;
    if (frame->func->type != ZEND_USER_FUNCTION || !fn.scope || !fn.function_name) {
        return {nullptr, nullptr};
    }
    if (zend_string_equals_literal(fn.function_name, "getCompiledRoutes") &&
        zend_string_equals_literal(fn.scope->name, "Symfony\\Component\\Routing\\Matcher\\Dumper\\CompiledUrlMatcherDumper")) {
        return {nullptr, cacheTemplates};
    }
    if ((zend_string_equals_literal(fn.function_name, "matchCollection") && zend_string_equals_cstr(fn.scope->name, urlMatcher, sizeof(urlMatcher) - 1)) ||
        (zend_string_equals_literal(fn.function_name, "doMatch") && zend_string_equals_cstr(fn.scope->name, compiledMatcher, sizeof(compiledMatcher) - 1))) {
        return {nullptr, onMatch};
    }
    return {nullptr, nullptr};
}
}
#endif

void ObserveSymfonyRouting() {
#if PHP_VERSION_ID >= 80200
    zend_observer_fcall_register(matcherHandlers);
#endif
}
