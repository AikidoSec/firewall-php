<?php

echo json_encode([
    'pid' => getmypid(),
    'sapi' => PHP_SAPI,
    'zts' => defined('PHP_ZTS') && PHP_ZTS,
    'aikido' => extension_loaded('aikido'),
]);
