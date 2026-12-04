--TEST--
Zen stops reading a raw body at the configured limit when its size is unknown
--ENV--
AIKIDO_MAX_BODY_SIZE_MB=1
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
        $length = min($count, 2 * 1024 * 1024 - self::$bytesRead);
        self::$bytesRead += $length;
        return str_repeat('x', $length);
    }

    public function stream_eof() {
        return self::$bytesRead === 2 * 1024 * 1024;
    }
}

stream_wrapper_unregister('php');
stream_wrapper_register('php', LargeRequestBody::class);
fclose(fopen(PHP_BINARY, 'rb'));
stream_wrapper_restore('php');
var_dump(LargeRequestBody::$bytesRead === 1024 * 1024);
?>
--EXPECT--
bool(true)
