<?php

if (empty($_SERVER['FRANKENPHP_WORKER'])) {
    echo json_encode(['skip' => 'Requires FrankenPHP worker mode']);
    return;
}

global $workerId;
$workerId = $workerId ?? bin2hex(random_bytes(8));
$decision = \aikido\should_whitelist_request();
echo json_encode(['worker' => $workerId, 'ip' => $decision->ip, 'remote' => $_SERVER['REMOTE_ADDR']]);
