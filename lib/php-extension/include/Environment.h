#pragma once

void LoadEnvironment(const std::string& tokenOverride);

void LoadProcessEnvironment();

void LoadDotEnvFile();

bool GetEnvBoolWithAllGetters(const std::string& env_key, bool default_value);
