<?php
if (!defined('CURLINFO_EFFECTIVE_METHOD')) {
    http_response_code(204);
    return;
}

$handle = curl_init('http://127.0.0.1:'.(int) $_GET['port'].'/tests/v1/responses');
curl_setopt_array($handle, [CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true]);
echo curl_exec($handle);
