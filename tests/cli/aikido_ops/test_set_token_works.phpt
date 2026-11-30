--TEST--	
Test \aikido\set_token with repeated tokens and switching back

--ENV--	
AIKIDO_LOG_LEVEL=INFO	

--FILE--	
<?php	

\aikido\set_token("your token here");
\aikido\set_token("your token here");
\aikido\set_token("different token");
\aikido\set_token("your token here");

?>	

--EXPECTREGEX--	
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*here"
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*oken"
\[AIKIDO\]\[INFO\]\[tid:\d+\] Token changed to "AIK_RUNTIME_\*\*\*here"
