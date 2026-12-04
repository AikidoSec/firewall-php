# Request body inspection limit

Your application still receives the entire request body, including uploaded files. By default, the PHP agent skips body inspection for uploads of **20 MiB and above**.

Set `AIKIDO_MAX_BODY_SIZE_MB` to a whole number from 1 to 2047 to change the cutoff in MiB.
