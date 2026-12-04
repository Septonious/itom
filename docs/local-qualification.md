# Local qualification before release Actions

Mandatory development order for all new ITOM RC candidates:

1. Synchronize main, active development branch and the shared ITOM analysis folder. Make one targeted change at a time; run relevant local Go tests (including race tests where applicable) after each change. Retain the output, including failures.
2. Commit the candidate locally, without pushing a release qualification receipt. Restore the pinned Go 1.27.1 toolchain and offline module cache when needed. Use Linux or WSL with the C compiler required for Go race detection, Python 3 and Git. Set GOPROXY=off and GOTOOLCHAIN=local when using the offline bundle.
3. Run `bash scripts/itom-local-qualify.sh`. This archives committed src, runs every ordinary Go package in mailstream, core, native and qualification using -race -count=1 -timeout 35m, and the Python qualification unit tests. JSON logs stream live. Failed runs are preserved, not certified. Fix failures, rerun targeted checks and repeat the complete gate. This is a correctness suite, not a substitute for tagged performance fixtures or field qualification.
4. Save the raw logs, exact source commit/tree, and generated receipt in the ITOM development archive. Only after all local tests pass, commit `.itom/local-qualification.txt` and push to the RC branch. The receipt is bound to the src Git tree, so a change to any src file invalidates it. The receipt is an operational audit record, not a cryptographic attestation of the execution environment.
5. The RC2 Actions workflow starts on receipt changes (ordinary development pushes do not launch the build). Manual dispatch must also pass the receipt check. CI retains targeted regression, Android unit tests and packaging/identity checks; it does not rerun the four full Go suites. Never bypass a failed local suite or silently relax thresholds. Preserve packaging results and exact binary checksums.

Existing runs keep their original workflow snapshot. Changing this workflow does not cancel already-running jobs.
