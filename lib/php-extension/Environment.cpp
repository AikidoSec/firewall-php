#include "Includes.h"

#include <climits>
#include <cstdlib>

// Minimum value to use for reporting once every X requests the collected stats to Agent
// As the report_stats_interval_to_agent is configurable, this define is used to ensure that the configured interval is NEVER less that 50 requests
#define MIN_REPORT_STATS_INTERVAL_TO_AGENT 50

std::string GetPhpEnvVariable(const std::string& env_key) {
    zval env_value;
    if (!CallPhpFunctionWithOneParam("getenv", env_key, &env_value) || Z_TYPE(env_value) != IS_STRING) {
        return "";
    }

    std::string env_value_str = Z_STRVAL_P(&env_value);
    zval_ptr_dtor(&env_value);

    if (env_key == "AIKIDO_TOKEN") {
        AIKIDO_LOG_DEBUG("php_env[%s] = %s\n", env_key.c_str(), AnonymizeToken(env_value_str).c_str());
    } else {
        AIKIDO_LOG_DEBUG("php_env[%s] = %s\n", env_key.c_str(), env_value_str.c_str());
    }
    return env_value_str;
}

std::string GetProcessEnvVariable(const std::string& env_key) {
    const char* env_value = getenv(env_key.c_str());
    if (!env_value) return "";
    
    if (env_key == "AIKIDO_TOKEN") {
        AIKIDO_LOG_DEBUG("process_env[%s] = %s\n", env_key.c_str(), AnonymizeToken(env_value).c_str());
    } else {
        AIKIDO_LOG_DEBUG("process_env[%s] = %s\n", env_key.c_str(), env_value);
    }
    return env_value;
}


void LoadDotEnvFile() {
    std::string docRoot = AIKIDO_GLOBAL(server).GetVar("DOCUMENT_ROOT");
    if (AIKIDO_GLOBAL(dotEnvCache).find(docRoot) != AIKIDO_GLOBAL(dotEnvCache).end()) {
        return;
    }

    // Try to load .env once per document root in this worker/thread.
    // Cached results remain unchanged until the worker restarts.
    AIKIDO_GLOBAL(dotEnvCache)[docRoot] = {};
    AIKIDO_LOG_DEBUG("Trying to load .env file, starting with DOCUMENT_ROOT: %s\n", docRoot.c_str());
    if (docRoot.empty()) {
        AIKIDO_LOG_DEBUG("DOCUMENT_ROOT is empty!\n");
        return;
    }
    std::string dotEnvPath = docRoot + "/../.env";
    std::ifstream envFile(dotEnvPath);

    if (!envFile.is_open()) {
        AIKIDO_LOG_DEBUG("Failed to open .env file: %s\n", dotEnvPath.c_str());

        // Try to open .env file from docRoot + "/.env" if not found at docRoot + "/../.env"
        dotEnvPath = docRoot + "/.env";
        envFile.open(dotEnvPath);
        if (!envFile.is_open()) {
            AIKIDO_LOG_DEBUG("Failed to open .env file: %s\n", dotEnvPath.c_str());
            return;
        }
    }
    AIKIDO_LOG_DEBUG("Found .env file: %s\n", dotEnvPath.c_str());

    std::string line;
    while (std::getline(envFile, line)) {
        line.erase(0, line.find_first_not_of(" \t"));

        // Remove 'export' for compatibility with Laravel's .env parser.
        if (line.substr(0, line.find_first_of(" \t")) == "export") {
            line.erase(0, 6);
            line.erase(0, line.find_first_not_of(" \t"));
        }

        // Skip empty lines and comments
        if (line.empty() || line[0] == '#') {
            continue;
        }

        // Check if line starts with env_key
        if (line.substr(0, 6) == "AIKIDO") {
            size_t pos = line.find('=');
            if (pos != std::string::npos) {
                std::string key = line.substr(0, pos);
                std::string value = line.substr(pos + 1);

                key.erase(0, key.find_first_not_of(" \t"));
                key.erase(key.find_last_not_of(" \t") + 1);

                value.erase(0, value.find_first_not_of(" \t"));
                size_t commentStart = value.find('#');
                if (value.length() >= 2 && (value.front() == '"' || value.front() == '\'')) {
                    commentStart = std::string::npos;
                    for (size_t end = 1; end < value.length(); ++end) {
                        if (value.front() == '"' && value[end] == '\\') {
                            ++end;
                        } else if (value[end] == value.front()) {
                            commentStart = value.find('#', end + 1);
                            break;
                        }
                    }
                }
                value = value.substr(0, commentStart);
                AIKIDO_GLOBAL(dotEnvCache)[docRoot][key] = value;
            }
        }
    }
    AIKIDO_LOG_DEBUG("Loaded .env file: %s\n", dotEnvPath.c_str());
}


/*
    FrankenPHP's Caddyfile env directive only populates $_SERVER, not the process environment.
    This function reads environment variables from $_SERVER for FrankenPHP compatibility.
*/
std::string GetFrankenEnvVariable(const std::string& env_key) {
    if (std::string(sapi_module.name) != "frankenphp") {
        return "";
    }
    
    // Force $_SERVER autoglobal to be initialized (it's lazily loaded in PHP)
    // This is CRITICAL in ZTS mode to ensure each thread gets request-specific $_SERVER values
    zend_is_auto_global_str(ZEND_STRL("_SERVER"));
    
    if (Z_TYPE(PG(http_globals)[TRACK_VARS_SERVER]) != IS_ARRAY) {
        AIKIDO_LOG_DEBUG("franken_env[%s] = (empty - $_SERVER not an array)\n", env_key.c_str());
        return "";
    }
    
    std::string env_value = AIKIDO_GLOBAL(server).GetVar(env_key.c_str());
    if (!env_value.empty()) {
        if (env_key == "AIKIDO_TOKEN") {
            AIKIDO_LOG_DEBUG("franken_env[%s] = %s\n", env_key.c_str(), AnonymizeToken(env_value).c_str());
        } else {
            AIKIDO_LOG_DEBUG("franken_env[%s] = %s\n", env_key.c_str(), env_value.c_str());
        }
    }
    return env_value;
}

std::string GetDotEnvVariable(const std::string& env_key) {
    const auto& cache = AIKIDO_GLOBAL(dotEnvCache);
    auto cached = cache.find(AIKIDO_GLOBAL(server).GetVar("DOCUMENT_ROOT"));
    if (cached == cache.end()) {
        return "";
    }
    const auto& dotEnv = cached->second;
    if (dotEnv.find(env_key) != dotEnv.end()) {
        if (env_key == "AIKIDO_TOKEN") {
            AIKIDO_LOG_DEBUG("dotenv[%s] = %s\n", env_key.c_str(), AnonymizeToken(dotEnv.at(env_key)).c_str());
        } else {
            AIKIDO_LOG_DEBUG("dotenv[%s] = %s\n", env_key.c_str(), dotEnv.at(env_key).c_str());
        }
        return dotEnv.at(env_key);
    }
    return "";
}

/*
    Load env variables from the following sources (priority order):
    - Process environment variables
    - FrankenPHP environment variables ($_SERVER - request-specific, thread-safe)
    - PHP environment variables 
    - .env file variables
    
    Order is critical: In multithreaded environments (FrankenPHP worker/classic, ZTS),
    getenv() returns cached process-level values that may belong to a different request.
    $_SERVER must be checked first to get fresh, request-specific environment data.
*/

using EnvGetterFn = std::string(*)(const std::string&);

const std::vector<EnvGetterFn> completeEnvGetters = {
    &GetProcessEnvVariable,
    &GetFrankenEnvVariable,
    &GetPhpEnvVariable,
    &GetDotEnvVariable
};

const std::vector<EnvGetterFn> processEnvGetters = {
    &GetProcessEnvVariable,
};

std::string ParseEnvValue(std::string value) {
    // Remove '\r' to handle Windows-style CRLF line endings.
    value.erase(0, value.find_first_not_of(" \t\r\n"));
    value.erase(value.find_last_not_of(" \t\r\n") + 1);

    // Match Laravel's env() handling of surrounding quotes.
    if (value.length() >= 2 &&
        (value.front() == '"' || value.front() == '\'') &&
        value.back() == value.front()) {
        value = value.substr(1, value.length() - 2);
    }
    return value;
}

std::string GetEnvVariable(const std::vector<EnvGetterFn>& envGetters, const std::string& env_key) {
    for (EnvGetterFn envGetter : envGetters) {
        std::string env_value = envGetter(env_key);
        if (!env_value.empty()) {
            return ParseEnvValue(env_value);
        }
    }
    return "";
}

std::string GetEnvString(const std::vector<EnvGetterFn>& envGetters, const std::string& env_key, const std::string default_value) {
    std::string env_value = GetEnvVariable(envGetters, env_key);
    if (!env_value.empty()) {
        return env_value;
    }
    return default_value;
}

bool GetBoolFromString(const std::string& env, bool default_value) {
    std::string env_value = ToLowercase(env);
    if (!env_value.empty()) {
        return (env_value == "1" || env_value == "true");
    }
    return default_value;
}

bool GetEnvBool(const std::vector<EnvGetterFn>& envGetters, const std::string& env_key, bool default_value) {
    return GetBoolFromString(GetEnvVariable(envGetters, env_key), default_value);
}

bool GetEnvBoolWithAllGetters(const std::string& env_key, bool default_value) {
    return GetBoolFromString(GetEnvVariable(completeEnvGetters, env_key), default_value);
}

unsigned int GetEnvNumber(const std::vector<EnvGetterFn>& envGetters, const std::string& env_key, unsigned int default_value) {
    std::string env_value = GetEnvVariable(envGetters, env_key);
    if (!env_value.empty()) {
        try {
            unsigned int number = std::stoi(env_value);
            if (number <= MIN_REPORT_STATS_INTERVAL_TO_AGENT) {
                return MIN_REPORT_STATS_INTERVAL_TO_AGENT;
            }
        }
        catch (...) {}
    }
    return default_value;
}

static int GetMaxBodyBytes(const std::vector<EnvGetterFn>& envGetters) {
    constexpr int bytesPerMiB = 1024 * 1024;
    const std::string value = GetEnvVariable(envGetters, "AIKIDO_MAX_BODY_SIZE_MB");
    char* end;
    const long mib = std::strtol(value.c_str(), &end, 10);
    if (end != value.c_str() + value.size() || mib <= 0 || mib > INT_MAX / bytesPerMiB) {
        return 20 * bytesPerMiB;
    }
    return static_cast<int>(mib) * bytesPerMiB;
}

/* Uses AIKIDO_ENDPOINT if set, otherwise picks the guard endpoint for the region encoded in the token */
std::string GetGuardEndpoint(const std::vector<EnvGetterFn>& envGetters, const std::string& token) {
    std::string configuredEndpoint = GetEnvVariable(envGetters, "AIKIDO_ENDPOINT");
    if (!configuredEndpoint.empty()) {
        return configuredEndpoint;
    }
    return GetGuardEndpointForRegion(ExtractRegionFromToken(token));
}

std::string GetGuardEndpointWithAllGetters(const std::string& token) {
    return GetGuardEndpoint(completeEnvGetters, token);
}

std::string GetRealtimeEndpoint(const std::vector<EnvGetterFn>& envGetters, const std::string& token) {
    std::string configuredEndpoint = GetEnvVariable(envGetters, "AIKIDO_REALTIME_ENDPOINT");
    if (!configuredEndpoint.empty()) {
        return configuredEndpoint;
    }
    return GetGuardEndpointForRegion(ExtractRegionFromToken(token));
}

std::string GetRealtimeEndpointWithAllGetters(const std::string& token) {
    return GetRealtimeEndpoint(completeEnvGetters, token);
}

void LoadEnvironmentFromGetters(const std::vector<EnvGetterFn>& envGetters) {
    auto& logLevelStr = AIKIDO_GLOBAL(log_level_str);
    auto& logLevel = AIKIDO_GLOBAL(log_level);
    if (GetEnvBool(envGetters, "AIKIDO_DEBUG", false)) {
        logLevelStr = "DEBUG";
        logLevel = AIKIDO_LOG_LEVEL_DEBUG;
    } else {
        logLevelStr = GetEnvString(envGetters, "AIKIDO_LOG_LEVEL", "WARN");
        logLevel = Log::ToLevel(logLevelStr);
    }

    AIKIDO_GLOBAL(blocking) = GetEnvBool(envGetters, "AIKIDO_BLOCK", false) || GetEnvBool(envGetters, "AIKIDO_BLOCKING", false);
    AIKIDO_GLOBAL(disable) = GetEnvBool(envGetters, "AIKIDO_DISABLE", false);
    AIKIDO_GLOBAL(collect_api_schema) = GetEnvBool(envGetters,"AIKIDO_FEATURE_COLLECT_API_SCHEMA", true);
    AIKIDO_GLOBAL(sse) = GetEnvBool(envGetters, "AIKIDO_FEATURE_SSE", false);
    AIKIDO_GLOBAL(localhost_allowed_by_default) = GetEnvBool(envGetters, "AIKIDO_LOCALHOST_ALLOWED_BY_DEFAULT", true);
    AIKIDO_GLOBAL(trust_proxy) = GetEnvString(envGetters, "AIKIDO_TRUST_PROXY", "true");
    AIKIDO_GLOBAL(max_body_bytes) = GetMaxBodyBytes(envGetters);
    AIKIDO_GLOBAL(client_ip_header) = GetEnvString(envGetters, "AIKIDO_CLIENT_IP_HEADER", "x-forwarded-for");
    AIKIDO_GLOBAL(disk_logs) = GetEnvBool(envGetters, "AIKIDO_DISK_LOGS", false);
    AIKIDO_GLOBAL(sapi_name) = sapi_module.name;
    AIKIDO_GLOBAL(token) = GetEnvString(envGetters, "AIKIDO_TOKEN", "");
    AIKIDO_GLOBAL(endpoint) = GetGuardEndpoint(envGetters, AIKIDO_GLOBAL(token));
    AIKIDO_GLOBAL(config_endpoint) = GetRealtimeEndpoint(envGetters, AIKIDO_GLOBAL(token));
    AIKIDO_GLOBAL(report_stats_interval_to_agent) = GetEnvNumber(envGetters, "AIKIDO_REPORT_STATS_INTERVAL", 100);
}

void LoadEnvironment() {
    LoadDotEnvFile();
    LoadEnvironmentFromGetters(completeEnvGetters);
}

void LoadProcessEnvironment() {
    LoadEnvironmentFromGetters(processEnvGetters);
}
