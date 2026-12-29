<?php

$requests = 0;
$handler = function () use (&$requests) {
    \aikido\worker_rinit();
    try {
        if ($_SERVER['REQUEST_URI'] === '/posts/aikido-123') {
            \aikido\register_param_matcher("tenant", "aikido-{digits}");
        }
        if ($_SERVER['REQUEST_URI'] === '/switch') {
            \aikido\set_token("worker-autoblock-b");
        }
        echo ++$requests;
    } finally {
        \aikido\worker_rshutdown();
    }
};

while (frankenphp_handle_request($handler)) {}
