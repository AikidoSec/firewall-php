--TEST--
Test shutdown functions are protected after exit inside \aikido\without_inspection

--ENV--
AIKIDO_LOG_LEVEL=ERROR
AIKIDO_BLOCK=1

--INI--
display_errors=0

--POST--
file=../file/test.txt

--FILE--
<?php

register_shutdown_function(function () {
    try {
        @file_get_contents('../file/test.txt');
        echo "allowed\n";
    } catch (Exception $e) {
        echo "blocked\n";
    }
});

\aikido\without_inspection(function () {
    exit();
});

?>

--EXPECT--
blocked
