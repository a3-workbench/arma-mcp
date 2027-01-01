# Contributing

Open pull requests against `master`. Use Conventional Commits for the PR
title and commits. Explain the change, link the issue and list checks run.

Run `make podman` to build and test in an isolated container. Use
`gofmt -w *.go` before submitting changes. The test suite exercises all
four tools through stdio with synthetic articles. Add a regression case
when fixing a bug. Keep the archive, indexes and private logs out of Git.

Use the [private reporting channel](SECURITY.md) for security issues.
