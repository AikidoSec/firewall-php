# Request body inspection limit

To skip inspection of large request bodies, set `AIKIDO_MAX_BODY_SIZE_MB`. For example, `AIKIDO_MAX_BODY_SIZE_MB=20` skips body inspection for requests of 20 MiB and above. Your application receives the entire request body, including uploaded files.
