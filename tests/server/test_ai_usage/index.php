<?php
if (!defined('CURLINFO_EFFECTIVE_METHOD')) {
    http_response_code(204);
    return;
}

$handle = curl_init('http://127.0.0.1:'.(int) $_GET['port'].'/tests/v1/responses');
curl_setopt_array($handle, [CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true]);
$response = curl_exec($handle);

$body = '';
curl_setopt($handle, CURLOPT_WRITEFUNCTION, function ($handle, $chunk) use (&$body) {
    $body .= $chunk;
    return strlen($chunk);
});
if (curl_exec($handle) !== true || $body !== $response) {
    throw new RuntimeException('cURL callback response changed');
}

echo $response;
