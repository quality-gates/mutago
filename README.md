# quality-gates/mutago v2.10.48 release check

Base `dcf99cbb89b8299e7ddd6f89557c542c22d9ec48`. Verified tree `3efcdbec6a8fdc5e037642cb031723c3680b5abc`. The only changed path is `CHANGELOG.md`. Removing the new release heading and reverting the two comparison lines reproduces the original file. The links will resolve after tagging. The remaining tree is identical to [the performance change](https://github.com/quality-gates/mutago/pull/420).

[Local checks](checks.txt) with Go 1.26.12 and GOMAXPROCS=1. The Go suite used a 30 minute per-package budget. The changed-line gate ran with one worker and a 120 second mutation timeout. No Go lines changed.
