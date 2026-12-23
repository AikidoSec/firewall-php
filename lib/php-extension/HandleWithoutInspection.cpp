#include "Includes.h"

ZEND_FUNCTION(without_inspection) {
    zend_fcall_info fci;
    zend_fcall_info_cache fcc;

    ZEND_PARSE_PARAMETERS_START(1, 1)
        Z_PARAM_FUNC(fci, fcc)
    ZEND_PARSE_PARAMETERS_END();

    zval result;
    ZVAL_UNDEF(&result);
    fci.retval = &result;

    AIKIDO_GLOBAL(withoutInspectionDepth)++;
    zend_try {
        zend_call_function(&fci, &fcc);
    } zend_catch {
        // Shutdown functions still run after a fatal error, or exit() on PHP 7.
        AIKIDO_GLOBAL(withoutInspectionDepth)--;
        zend_bailout();
    } zend_end_try();
    AIKIDO_GLOBAL(withoutInspectionDepth)--;

    if (Z_ISUNDEF(result)) {
        return;
    }
    if (Z_ISREF(result)) {
        zend_unwrap_reference(&result);
    }
    ZVAL_COPY_VALUE(return_value, &result);
}

bool IsInspectionDisabled() {
    return AIKIDO_GLOBAL(withoutInspectionDepth) > 0;
}
