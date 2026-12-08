#include "Includes.h"

ZEND_FUNCTION(set_route_template) {
    char* path = nullptr;
    size_t length = 0;
    ZEND_PARSE_PARAMETERS_START(1, 1)
        Z_PARAM_STRING(path, length)
    ZEND_PARSE_PARAMETERS_END();

    if (IsAikidoDisabledOrBypassed()) {
        RETURN_FALSE;
    }

    RETURN_BOOL(AIKIDO_GLOBAL(requestProcessorInstance).SetRouteTemplate(GoString{path, static_cast<ptrdiff_t>(length)}));
}
