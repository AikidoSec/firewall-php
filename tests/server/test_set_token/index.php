<?php

if (extension_loaded('aikido')) {
    \aikido\set_token("my-test-token");
    \aikido\auto_block_request();
    if (isset($_GET['switch_site'])) {
        \aikido\set_token("site-b-test-token");
        \aikido\auto_block_request();
    }
}

echo "Something";

?>
