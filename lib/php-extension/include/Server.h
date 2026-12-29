#pragma once

class Server {
   private:
    zval* GetServerVar();
    std::string ReadRawBody(size_t maxBodyBytes);

   public:
    Server() = default;

    std::string GetVar(const char* var);

    std::string GetHeader(const std::string& name);

    std::string GetMethod();
    
    std::string GetMethodFromQuery();

    std::string GetRoute();

    std::string GetStatusCode();

    std::string GetUrl();

    std::string GetBody();

    std::string GetQuery();

    std::string GetHeaders();

    std::string GetPost();

    bool IsHttps();

    ~Server() = default;
};
