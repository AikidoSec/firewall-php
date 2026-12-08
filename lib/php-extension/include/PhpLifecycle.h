

class PhpLifecycle {
   public:
    PhpLifecycle() = default;
    ~PhpLifecycle() = default;

    void ModuleInit();

    static pid_t GetServerPID();

    void RequestInit();

    void RequestShutdown();

    void ModuleShutdown();

    void HookAll();

    void UnhookAll();

    bool IsRequestHandledInMainPid() const;
};
