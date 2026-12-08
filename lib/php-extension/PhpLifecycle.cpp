#include "Includes.h"

static pid_t startupPID = 0;

void PhpLifecycle::ModuleInit() {
    startupPID = getpid();

    /* If SAPI name is "cli" run in "simple" mode */
    if (AIKIDO_GLOBAL(sapi_name) == "cli") {
        AIKIDO_LOG_INFO("MINIT finished earlier because we run in CLI mode!\n");
        return;
    }

    AIKIDO_LOG_INFO("Main PID is: %u\n", startupPID);
    if (!AIKIDO_GLOBAL(agent).Init()) {
        AIKIDO_LOG_INFO("Aikido Agent initialization failed!\n");
    } else {
        AIKIDO_LOG_INFO("Aikido Agent initialization succeeded!\n");
    }
}

pid_t PhpLifecycle::GetServerPID() {
    // PHP-FPM can daemonize after the extension records the startup PID.
    // A forked worker's parent is the master that stays alive when idle workers exit.
    return getpid() == startupPID ? startupPID : getppid();
}

bool PhpLifecycle::IsRequestHandledInMainPid() const {
    // Skip any Aikido work that would dlopen aikido-request-processor.so in
    // the php-fpm / apache master's opcache.preload virtual RINIT cycle:
    // loading the Go runtime there would make every forked worker inherit
    // a runtime whose scheduler threads do not exist in its address space.
    #ifndef ZTS
        if (startupPID != 0 && startupPID == getpid()) {
            if (AIKIDO_GLOBAL(sapi_name) == "fpm-fcgi" || AIKIDO_GLOBAL(sapi_name) == "apache2handler") {
                return true;
            }
        }
    #endif
    return false;
}


void PhpLifecycle::RequestInit() {
    if (IsRequestHandledInMainPid()) {
        AIKIDO_LOG_INFO("Skipping RequestInit in %s master (pid %d == mainPID; "
                        "likely opcache.preload virtual RINIT). Workers will "
                        "initialize the request processor after fork.\n",
                        AIKIDO_GLOBAL(sapi_name).c_str(), (int)getpid());
        return;
    }

    AIKIDO_GLOBAL(action).Reset();
    AIKIDO_GLOBAL(requestCache).Reset();
    
    AIKIDO_GLOBAL(requestProcessorInstance).RequestInit();
    AIKIDO_GLOBAL(checkedAutoBlock) = false;
    AIKIDO_GLOBAL(checkedShouldBlockRequest) = false;
    AIKIDO_GLOBAL(checkedWhitelistRequest) = false;
    AIKIDO_GLOBAL(isIpBypassed) = false;
    InitIpBypassCheck();
}

void PhpLifecycle::RequestShutdown() {
    if (IsRequestHandledInMainPid()) {
        return;
    }
    AIKIDO_GLOBAL(requestProcessorInstance).RequestShutdown();
}

void PhpLifecycle::ModuleShutdown() {
    if (startupPID == getpid()) {
        AIKIDO_LOG_INFO("Module shutdown called on main PID.\n");
        AIKIDO_LOG_INFO("Unhooking functions...\n");
        AIKIDO_LOG_INFO("Uninitializing Aikido Agent...\n");
        AIKIDO_GLOBAL(agent).Uninit();
        UnhookAll();
    } else {
        #ifndef ZTS
            AIKIDO_LOG_INFO("Module shutdown NOT called on main PID. Uninitializing Aikido Request Processor...\n");
            requestProcessor.Uninit();
        #endif
    }
}

void PhpLifecycle::HookAll() {
    HookFunctions();
    HookMethods();
    HookFileCompilation();
    HookAstProcess();
}

void PhpLifecycle::UnhookAll() {
    UnhookFunctions();
    UnhookMethods();
    UnhookFileCompilation();
    UnhookAstProcess();
}
