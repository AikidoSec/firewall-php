--TEST--
Test ssrf (file_get_contents with a mixed-case PHP filter and HTTP scheme)

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_BLOCK=1

--POST--
url=php://FiLtEr/resource=hTtP://127.0.0.1:8081

--FILE--
<?php

file_get_contents($_POST['url']);

?>

--EXPECTREGEX--
.*Fatal error: Uncaught Exception: Aikido firewall has blocked a server-side request forgery.*
