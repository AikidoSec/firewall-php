<?php

header("X-PHP-SAPI: " . PHP_SAPI);
if ($_SERVER["REQUEST_URI"] === "/worker") {
    // Overlap the two probes so the FPM pool dispatches them to distinct workers.
    usleep(100000);
    header("X-Worker-Pid: " . getmypid());
    \aikido\set_user("config-stream-user");
    if (\aikido\should_block_request()->block) {
        http_response_code(403);
    }
}
echo "Something";

?>
