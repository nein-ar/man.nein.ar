# man.nein.ar

Source for [man.nein.ar](https://man.nein.ar): the documentation of MICE, its
manual, and the man pages of Alpine Linux, FreeBSD, NetBSD and OpenBSD.

`cmd/gendoc` builds `pub/` with [dejot](https://github.com/nein-ar/dejot) and the
theme of [quixotist](https://github.com/nein-ar/quixotist). GitHub Actions
publishes it, weekly and on every push.

    go run ./cmd/gendoc

It needs `mandoc` and `zstd`. `config.toml` names the systems and documents.

## The MICE part

`mice/` is a copy taken from a checkout of MICE, so that the site builds without
one. Refresh it after its documents or tools change:

    sh scripts/sync-mice.sh /path/to/MICE

## Other systems

Their pages come from the database dump of [manned.org](https://manned.org). One
page is made for each text; the other names of a text redirect to it. FreeBSD is
its base system alone: the pages of its ports would take the site past what
GitHub Pages hosts, and the build fails when it grows past `limit_mb`.

`dump` may be a `file:///` directory with the same tables, to try a change on a
few rows.
