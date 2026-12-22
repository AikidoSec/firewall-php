#include "Includes.h"

static RequestProcessor requestProcessor;

void* RequestProcessor::CreateInstance(uint64_t threadId) {
    std::lock_guard<std::mutex> lock(this->syncMutex);

    // Load the Go runtime after fork so PHP-FPM workers start their own runtime threads.
    if (!this->Init()) {
        if (this->libHandle) {
            dlclose(this->libHandle);
            this->libHandle = nullptr;
        }
        return nullptr;
    }

    void* instance = this->createInstanceFn(threadId, GoContextCallback);
    if (instance) {
        ++this->activeInstances;
    }
    return instance;
}

bool RequestProcessor::Init() {
    if (this->initFailed) {
        return false;
    }
    if (this->libHandle) {
        return true;
    }

    if (AIKIDO_GLOBAL(disable)) {
        AIKIDO_LOG_INFO("Request Processor initialization skipped because AIKIDO_DISABLE is set to 1!\n");
        return false;
    }

    std::string requestProcessorLibPath = "/opt/aikido-" + std::string(PHP_AIKIDO_VERSION) + "/aikido-request-processor.so";
    this->libHandle = dlopen(requestProcessorLibPath.c_str(), RTLD_LAZY);
    if (!this->libHandle) {
        const char* err = dlerror();
        AIKIDO_LOG_ERROR("Error loading the Aikido Request Processor library from %s: %s! If Zen was upgraded, restart your PHP service.\n", requestProcessorLibPath.c_str(), err);
        this->initFailed = true;
        return false;
    }

    AIKIDO_LOG_INFO("Initializing Aikido Request Processor...\n");

    this->createInstanceFn = (CreateInstanceFn)dlsym(libHandle, "CreateInstance");
    this->destroyInstanceFn = (DestroyInstanceFn)dlsym(libHandle, "DestroyInstance");

    RequestProcessorInitFn requestProcessorInitFn = (RequestProcessorInitFn)dlsym(libHandle, "RequestProcessorInit");
    this->initInstanceFn = (InitInstanceFn)dlsym(libHandle, "InitInstance");
    this->requestProcessorContextInitFn = (RequestProcessorContextInitFn)dlsym(libHandle, "RequestProcessorContextInit");
    this->requestProcessorConfigUpdateFn = (RequestProcessorConfigUpdateFn)dlsym(libHandle, "RequestProcessorConfigUpdate");
    this->requestProcessorSetUserFn = (RequestProcessorSetUserFn)dlsym(libHandle, "RequestProcessorSetUser");
    this->isAIURLFn = (IsAIURLFn)dlsym(libHandle, "RequestProcessorIsAIURL");
    this->captureAIResponseFn = (CaptureAIResponseFn)dlsym(libHandle, "RequestProcessorCaptureAIResponse");
    this->requestProcessorOnEventFn = (RequestProcessorOnEventFn)dlsym(libHandle, "RequestProcessorOnEvent");
    this->requestProcessorGetBlockingModeFn = (RequestProcessorGetBlockingModeFn)dlsym(libHandle, "RequestProcessorGetBlockingMode");
    this->requestProcessorReportStatsFn = (RequestProcessorReportStats)dlsym(libHandle, "RequestProcessorReportStats");
    this->requestProcessorUninitFn = (RequestProcessorUninitFn)dlsym(libHandle, "RequestProcessorUninit");
    if (!this->createInstanceFn ||
        !this->initInstanceFn ||
        !this->destroyInstanceFn ||
        !requestProcessorInitFn ||
        !this->requestProcessorContextInitFn ||
        !this->requestProcessorConfigUpdateFn ||
        !this->requestProcessorSetUserFn ||
        !this->requestProcessorOnEventFn ||
        !this->requestProcessorGetBlockingModeFn ||
        !this->requestProcessorReportStatsFn ||
        !this->requestProcessorUninitFn) {
        AIKIDO_LOG_ERROR("Error loading symbols from the Aikido Request Processor library!\n");
        this->initFailed = true;
        return false;
    }

    if (!requestProcessorInitFn(GoCreateString(AIKIDO_GLOBAL(sapi_name)), static_cast<GoInt32>(PhpLifecycle::GetServerPID()))) {
        AIKIDO_LOG_ERROR("Failed to initialize Aikido Request Processor!\n");
        this->initFailed = true;
        return false;
    }

    AIKIDO_GLOBAL(logger).Init();

    AIKIDO_LOG_INFO("Aikido Request Processor initialized successfully (SAPI: %s)!\n", AIKIDO_GLOBAL(sapi_name).c_str());
    return true;
}

static std::string GetRuntimePhpVersion() {
    zval* version = zend_get_constant_str(ZEND_STRL("PHP_VERSION"));
    if (version && Z_TYPE_P(version) == IS_STRING) {
        return Z_STRVAL_P(version);
    }
    return "";
}

static std::string GetInitData() {
    unordered_map<std::string, std::string> packages = GetPackages();
    json initData = {
        {"token", AIKIDO_GLOBAL(token)},
        {"disabled", AIKIDO_GLOBAL(disable)},
        {"platform_name", AIKIDO_GLOBAL(sapi_name)},
        {"platform_version", GetRuntimePhpVersion()},
        {"endpoint", AIKIDO_GLOBAL(endpoint)},
        {"config_endpoint", AIKIDO_GLOBAL(config_endpoint)},
        {"log_level", AIKIDO_GLOBAL(log_level_str)},
        {"blocking", AIKIDO_GLOBAL(blocking)},
        {"disk_logs", AIKIDO_GLOBAL(disk_logs)},
        {"localhost_allowed_by_default", AIKIDO_GLOBAL(localhost_allowed_by_default)},
        {"collect_api_schema", AIKIDO_GLOBAL(collect_api_schema)},
        {"sse", AIKIDO_GLOBAL(sse)},
        {"packages", packages}};
    return NormalizeAndDumpJson(initData);
}

void RequestProcessor::DestroyInstance(uint64_t threadId) {
    std::lock_guard<std::mutex> lock(this->syncMutex);
    this->destroyInstanceFn(threadId);
    if (--this->activeInstances != 0) {
        return;
    }

    this->requestProcessorUninitFn(nullptr);
    dlclose(this->libHandle);
    this->libHandle = nullptr;
}

bool RequestProcessorInstance::ContextInit() {
    if (!this->requestInitialized || requestProcessor.requestProcessorContextInitFn == nullptr || this->requestProcessorInstance == nullptr) {
        return false;
    }
    return requestProcessor.requestProcessorContextInitFn(this->requestProcessorInstance);
}

bool RequestProcessorInstance::SendEvent(EVENT_ID eventId, std::string& output) {
    if (!this->requestInitialized || requestProcessor.requestProcessorOnEventFn == nullptr || this->requestProcessorInstance == nullptr) {
        return false;
    }

    AIKIDO_LOG_DEBUG("Sending event %s...\n", GetEventName(eventId));

    char* charPtr = requestProcessor.requestProcessorOnEventFn(this->requestProcessorInstance, eventId);
    if (!charPtr) {
        AIKIDO_LOG_DEBUG("Got event reply: nullptr\n");
        return true;
    }

    if (eventId != EVENT_GET_AUTO_BLOCKING_STATUS && eventId != EVENT_WORKER_SIDEQUEST) {
        AIKIDO_LOG_DEBUG("Got event reply: %s\n", charPtr);
    }

    output = charPtr;
    free(charPtr);
    return true;
}

bool RequestProcessorInstance::IsAIURL(const std::string& url) const {
    return requestInitialized && requestProcessor.isAIURLFn && requestProcessor.isAIURLFn(GoCreateString(url));
}

void RequestProcessorInstance::CaptureAIResponse(const std::string& url, GoString body) {
    if (requestInitialized && requestProcessor.captureAIResponseFn && requestProcessorInstance) {
        requestProcessor.captureAIResponseFn(requestProcessorInstance, GoCreateString(url), body);
    }
}

bool RequestProcessorInstance::SetUser(const std::string& id, const std::string& username) {
    if (!this->requestInitialized || requestProcessor.requestProcessorSetUserFn == nullptr || this->requestProcessorInstance == nullptr) {
        return false;
    }

    return requestProcessor.requestProcessorSetUserFn(this->requestProcessorInstance, GoCreateString(id), GoCreateString(username));
}

void RequestProcessorInstance::SendPreRequestEvent() {
    try {
        std::string outputEvent;
        SendEvent(EVENT_PRE_REQUEST, outputEvent);
        AIKIDO_GLOBAL(action).Execute(outputEvent);
    } catch (const std::exception& e) {
        AIKIDO_LOG_ERROR("Exception encountered in processing request init metadata: %s\n", e.what());
    }
}

void RequestProcessorInstance::SendPostRequestEvent() {
    try {
        std::string outputEvent;
        SendEvent(EVENT_POST_REQUEST, outputEvent);
        AIKIDO_GLOBAL(action).Execute(outputEvent);
    } catch (const std::exception& e) {
        AIKIDO_LOG_ERROR("Exception encountered in processing request shutdown metadata: %s\n", e.what());
    }
}

/*
    If the blocking mode is set from agent (different than -1), return that.
        Otherwise, return the env variable AIKIDO_BLOCK.
*/
bool RequestProcessorInstance::IsBlockingEnabled() {
    if (!this->requestInitialized || requestProcessor.requestProcessorGetBlockingModeFn == nullptr || this->requestProcessorInstance == nullptr) {
        return false;
    }
    int ret = requestProcessor.requestProcessorGetBlockingModeFn(this->requestProcessorInstance);
    if (ret == -1) {
        ret = AIKIDO_GLOBAL(blocking);
    }
    if (ret == 1) {
        AIKIDO_LOG_INFO("Blocking is enabled!\n");
    }
    return ret;
}

bool RequestProcessorInstance::ReportStats() {
    if (requestProcessor.requestProcessorReportStatsFn == nullptr) {
        return false;
    }
    auto& statsMap = this->stats;
    for (std::unordered_map<std::string, SinkStats>::const_iterator it = statsMap.begin(); it != statsMap.end(); ++it) {
        const std::string& sink = it->first;
        const SinkStats& sinkStats = it->second;
        requestProcessor.requestProcessorReportStatsFn(
            this->requestProcessorInstance,
            GoCreateString(sink),
            GoCreateString(sinkStats.kind),
            sinkStats.attacksDetected,
            sinkStats.attacksBlocked,
            sinkStats.interceptorThrewError,
            sinkStats.withoutContext,
            static_cast<GoInt>(sinkStats.timings.size()),
            GoCreateSlice(sinkStats.timings)
        );
    }
    statsMap.clear();
    return true;
}

bool RequestProcessorInstance::RequestInit() {
    const std::string sapiName = sapi_module.name;
    const bool servesMultipleSites = sapiName == "apache2handler" || sapiName == "frankenphp" || sapiName == "fpm-fcgi";
    const bool reloadConfig = servesMultipleSites || AIKIDO_GLOBAL(disable) || AIKIDO_GLOBAL(token).empty();
    if (reloadConfig || !this->requestProcessorInstance) {
        this->LoadConfig();
    }

    if (!this->requestProcessorInstance) {
        this->threadId = GetThreadID();
        this->requestProcessorInstance = requestProcessor.CreateInstance(this->threadId);
        if (!this->requestProcessorInstance) {
            return false;
        }
        if (!requestProcessor.initInstanceFn(this->requestProcessorInstance, GoCreateString(GetInitData()))) {
            AIKIDO_LOG_ERROR("Failed to initialize Go RequestProcessorInstance!\n");
            return false;
        }

        AIKIDO_LOG_INFO("Created Go RequestProcessorInstance (threadId: %lu)\n", this->threadId);
    }

    AIKIDO_LOG_DEBUG("RINIT started!\n");

    if (AIKIDO_GLOBAL(disable) == true) {
        if (!this->stats.empty()) {
            this->stats.clear();
        }
        AIKIDO_LOG_INFO("Request Processor initialization skipped because AIKIDO_DISABLE is set to 1!\n");
        return true;
    }

    this->requestInitialized = true;
    this->numberOfRequests++;

    ContextInit();
    SendPreRequestEvent();

    if ((this->numberOfRequests % AIKIDO_GLOBAL(report_stats_interval_to_agent)) == 0) {
        AIKIDO_GLOBAL(requestProcessorInstance).ReportStats();
    }
    return true;
}

void RequestProcessorInstance::LoadConfig(const std::string& userProvidedToken) {
    const std::string previousToken = AIKIDO_GLOBAL(token);
    const bool previousDisabled = AIKIDO_GLOBAL(disable);
    if (!userProvidedToken.empty() && (!this->requestProcessorInstance || userProvidedToken == previousToken)) {
        return;
    }

    LoadEnvironment(userProvidedToken);
    if (!this->requestProcessorInstance ||
        (previousToken == AIKIDO_GLOBAL(token) && previousDisabled == AIKIDO_GLOBAL(disable))) {
        return;
    }

    AIKIDO_LOG_INFO("Reloading Aikido config...\n");
    // Attribute accumulated stats to the old site before selecting the new one.
    this->ReportStats();
    std::string initJson = GetInitData();
    requestProcessor.requestProcessorConfigUpdateFn(this->requestProcessorInstance, GoCreateString(initJson));
}

void RequestProcessorInstance::RequestShutdown() {
    if (!this->requestInitialized) {
        return;
    }

    if (!AIKIDO_GLOBAL(requestCache).servedSidequest) {
        SendPostRequestEvent();
    }
    this->requestInitialized = false;
}

RequestProcessorInstance::~RequestProcessorInstance() {
    // PHP_GSHUTDOWN may run without usable ZTS globals. Keep this path free of AIKIDO_GLOBAL and PHP API calls.
    if (this->requestProcessorInstance) {
        this->ReportStats();
        requestProcessor.DestroyInstance(this->threadId);
    }
}
