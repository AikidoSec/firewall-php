--TEST--
Test aikido.token takes precedence over the environment and \aikido\set_token

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_TOKEN=token-from-env

--INI--
aikido.token=token-from-ini

--FILE--
<?php

var_dump(\aikido\set_token("token-from-code"));

ob_start();
phpinfo(INFO_MODULES);
echo str_contains(ob_get_clean(), "token-from-ini") ? "leaked\n" : "redacted\n";

?>

--EXPECTREGEX--
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*-ini"
bool\(false\)
redacted
