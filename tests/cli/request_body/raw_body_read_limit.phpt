--TEST--
Zen stops reading a raw body at 50 MiB when its size is unknown
--FILE--
<?php
// Running the fixture from stdin lets it install the stream wrapper before Zen inspects a script filename.
passthru(escapeshellarg(PHP_BINARY));
?>
--STDIN--
<?php
class LargeRequestBody {
    public $context;
    public static $bytesRead = 0;

    public function stream_open($path, $mode, $options, &$openedPath) {
        return $path === 'php://input';
    }

    public function stream_read($count) {
        $length = min($count, 51 * 1024 * 1024 - self::$bytesRead);
        self::$bytesRead += $length;
        return str_repeat('x', $length);
    }

    public function stream_eof() {
        return self::$bytesRead === 51 * 1024 * 1024;
    }
}

stream_wrapper_unregister('php');
stream_wrapper_register('php', LargeRequestBody::class);
fclose(fopen(PHP_BINARY, 'rb'));
stream_wrapper_restore('php');
var_dump(LargeRequestBody::$bytesRead === 50 * 1024 * 1024);
?>
--EXPECT--
bool(true)
