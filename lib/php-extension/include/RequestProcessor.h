#pragma once

#include "Stats.h"

typedef void* (*CreateInstanceFn)(uint64_t threadId, ContextCallback);
typedef GoUint8 (*InitInstanceFn)(void* instancePtr, GoString initJson);
typedef void (*DestroyInstanceFn)(uint64_t threadId);

// Updated typedefs with instance pointer as first parameter
typedef GoUint8 (*RequestProcessorInitFn)(GoString platformName, GoInt32 serverPID);
typedef GoUint8 (*RequestProcessorContextInitFn)(void* instancePtr);
typedef GoUint8 (*RequestProcessorConfigUpdateFn)(void* instancePtr, GoString initJson);
typedef GoUint8 (*RequestProcessorSetUserFn)(void* instancePtr, GoString id, GoString username);
typedef GoUint8 (*IsAIURLFn)(GoString url);
typedef void (*CaptureAIResponseFn)(void* instancePtr, GoString url, GoString body);
typedef char* (*RequestProcessorOnEventFn)(void* instancePtr, GoInt eventId);
typedef int (*RequestProcessorGetBlockingModeFn)(void* instancePtr);
typedef void (*RequestProcessorReportStats)(void* instancePtr, GoString, GoString, GoInt32, GoInt32, GoInt32, GoInt32, GoInt32, GoSlice);
typedef void (*RequestProcessorUninitFn)(void* instancePtr);

class RequestProcessor {
   private:
    std::mutex syncMutex;
    size_t activeInstances = 0;
    bool initFailed = false;
    void* libHandle = nullptr;
    CreateInstanceFn createInstanceFn = nullptr;
    DestroyInstanceFn destroyInstanceFn = nullptr;
    RequestProcessorUninitFn requestProcessorUninitFn = nullptr;

    bool Init();

   public:
    InitInstanceFn initInstanceFn = nullptr;
    RequestProcessorContextInitFn requestProcessorContextInitFn = nullptr;
    RequestProcessorConfigUpdateFn requestProcessorConfigUpdateFn = nullptr;
    RequestProcessorSetUserFn requestProcessorSetUserFn = nullptr;
    IsAIURLFn isAIURLFn = nullptr;
    CaptureAIResponseFn captureAIResponseFn = nullptr;
    RequestProcessorOnEventFn requestProcessorOnEventFn = nullptr;
    RequestProcessorGetBlockingModeFn requestProcessorGetBlockingModeFn = nullptr;
    RequestProcessorReportStats requestProcessorReportStatsFn = nullptr;

    void* CreateInstance(uint64_t threadId);
    void DestroyInstance(uint64_t threadId);
};

class RequestProcessorInstance {
   private:
    std::unordered_map<std::string, SinkStats> stats;
    bool requestInitialized = false;
    void* requestProcessorInstance = nullptr;
    uint64_t numberOfRequests = 0;
    uint64_t threadId = 0;

    bool ContextInit();
    void SendPreRequestEvent();
    void SendPostRequestEvent();

   public:
    RequestProcessorInstance() = default;
    std::unordered_map<std::string, SinkStats>& Stats() { return stats; }

    bool RequestInit();
    bool IsRequestInitialized() const { return requestInitialized; }
    bool SendEvent(EVENT_ID eventId, std::string& output);
    bool IsAIURL(const std::string& url) const;
    void CaptureAIResponse(const std::string& url, GoString body);
    bool SetUser(const std::string& id, const std::string& username);
    bool IsBlockingEnabled();
    bool ReportStats();
    void LoadConfig(const std::string& userProvidedToken = "");
    void RequestShutdown();

    ~RequestProcessorInstance();
};
