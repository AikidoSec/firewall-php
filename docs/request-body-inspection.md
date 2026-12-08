# Request body inspection limit

Your application receives the entire request body, including uploaded files. The PHP agent skips body inspection when the body reaches the cutoff. The default cutoff is 2,147,483,647 bytes (just under 2 GiB).

Set `AIKIDO_MAX_BODY_SIZE_MB` to a whole number from 1 to 2047 to choose a lower cutoff in MiB. For example, `AIKIDO_MAX_BODY_SIZE_MB=20` skips inspection for bodies of 20 MiB and above.
