--TEST--
Test ssrf (nested php filters preserve /resource= in the URL path)

--ENV--
AIKIDO_LOG_LEVEL=INFO
AIKIDO_BLOCK=1

--POST--
url=pHp://FiLtEr/resource=PHP://FILTER/resource=http://127.0.0.1:8081/resource=https://example.com

--FILE--
<?php

file_get_contents($_POST['url']);

?>

--EXPECTREGEX--
.*Fatal error: Uncaught Exception: Aikido firewall has blocked a server-side request forgery.*
