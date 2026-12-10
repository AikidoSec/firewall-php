<?php

$requestBody = file_get_contents('php://input');
$data = json_decode($requestBody, true);

$_SERVER['REMOTE_ADDR'] = '5.2.190.71';

if (extension_loaded('aikido')) {
    \aikido\set_user($data['user'], "Test user");

    $decision = \aikido\should_block_request();

    if ($decision->block && $decision->type == "ratelimited" && $decision->trigger == "user") {
        http_response_code(429);
        echo "Rate limit exceeded";
        exit();
    }
}

echo "Request successful!";

?>
