--TEST--
Test \aikido\without_inspection skips attack checks only inside the callback

--ENV--
AIKIDO_LOG_LEVEL=ERROR
AIKIDO_BLOCK=1

--POST--
file=../file/test.txt

--FILE--
<?php

function read($label) {
    try {
        @file_get_contents('../file/test.txt');
        echo "$label: allowed\n";
    } catch (Exception $e) {
        echo "$label: blocked\n";
    }
}

read('before');

echo \aikido\without_inspection(function () {
    read('inside');
    \aikido\without_inspection(function () {
        read('nested');
    });
    read('after nested');
    return "returned value\n";
});

read('after');

try {
    \aikido\without_inspection(function () {
        throw new RuntimeException('from callback');
    });
} catch (RuntimeException $e) {
    echo $e->getMessage(), "\n";
}

read('after exception');

?>

--EXPECT--
before: blocked
inside: allowed
nested: allowed
after nested: allowed
returned value
after: blocked
from callback
after exception: blocked
