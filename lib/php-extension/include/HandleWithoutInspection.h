#pragma once

ZEND_BEGIN_ARG_INFO_EX(arginfo_aikido_without_inspection, 0, 0, 1)
    ZEND_ARG_TYPE_INFO(0, callback, IS_CALLABLE, 0)
ZEND_END_ARG_INFO()

ZEND_FUNCTION(without_inspection);

bool IsInspectionDisabled();
