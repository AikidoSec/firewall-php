# `\aikido\without_inspection()`

Most apps won't need `\aikido\without_inspection()`. Use it only for a confirmed false positive, when Zen flags an operation you've verified is safe. Keep the callback small: Zen skips attack checks for the callback. The rest of the request stays protected.

```php
$result = \aikido\without_inspection(fn() => runVerifiedSafeOperation());
```

Inside the callback, Zen does not detect or block attacks, or enforce outbound hostname rules.

The wrapper returns whatever the callback returns.
