--TEST--
Test \aikido\without_inspection runs the callback when Zen is disabled

--ENV--
AIKIDO_DISABLE=1

--FILE--
<?php

echo \aikido\without_inspection(function () {
    return "returned value\n";
});

?>

--EXPECT--
returned value
