<?php

if ($_SERVER['REQUEST_URI'] === '/hold') {
    $port = (int) $_SERVER['SERVER_PORT'];
    echo file_get_contents("http://127.0.0.1:$port/recycle");
    // FrankenPHP can send the response before it recycles the thread. Keep /hold active through teardown.
    sleep(1);
}
echo "ok";
