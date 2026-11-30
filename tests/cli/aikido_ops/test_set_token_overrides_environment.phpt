--TEST--
Test \aikido\set_token overrides the environment token

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_TOKEN=token-from-env

--FILE--
<?php

\aikido\set_token("token-from-code");

?>

--EXPECTREGEX--
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*-env"
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*code"
