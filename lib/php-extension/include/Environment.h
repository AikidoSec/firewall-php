#pragma once

void LoadEnvironment();

void LoadProcessEnvironment();

std::string GetProcessEnvVariable(const std::string& env_key);

void LoadDotEnvFile();

bool GetEnvBoolWithAllGetters(const std::string& env_key, bool default_value);

std::string GetGuardEndpointWithAllGetters(const std::string& token);
