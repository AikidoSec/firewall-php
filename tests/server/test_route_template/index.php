<?php

$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$templates = [
    '/records/' => '/records/{id}',
    '/entries/' => '/entries/{key}',
];
foreach ($templates as $prefix => $template) {
    if (strpos($path, $prefix) === 0) {
        if (!\aikido\set_route_template($template)) {
            http_response_code(500);
        }
        break;
    }
}
