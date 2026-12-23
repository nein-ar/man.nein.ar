# man.nein.ar

Source for [man.nein.ar](https://man.nein.ar): the documentation of MICE and
its manual.

`cmd/gendoc` builds `pub/` with [dejot](https://github.com/nein-ar/dejot) and the
theme of [quixotist](https://github.com/nein-ar/quixotist). GitHub Actions
publishes it, weekly and on every push.

    go run ./cmd/gendoc

It needs `mandoc`. `config.toml` names the documents and the directories of
manual sources.

## The MICE part

`mice/` is a copy taken from a checkout of MICE, so that the site builds without
one. Refresh it after its documents or tools change:

    sh scripts/sync-mice.sh /path/to/MICE
