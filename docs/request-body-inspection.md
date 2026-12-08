# Request body inspection limit

Your application receives the entire request body, including uploaded files. The default cutoff for body inspection is just under 2 GiB.

Set `AIKIDO_MAX_BODY_SIZE_MB` to a whole number from 1 to 2047 to choose a lower cutoff in MiB. For example, `AIKIDO_MAX_BODY_SIZE_MB=20` skips inspection for bodies of 20 MiB and above.
