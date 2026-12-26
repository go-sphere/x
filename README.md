# go-sphere/x

Supplementary packages for [sphere](https://github.com/go-sphere/sphere): larger
modules whose APIs are not settled yet. They build on sphere's public
interfaces; nothing here is covered by sphere's compatibility checks.

| Package | Purpose |
|---|---|
| `reverseproxy` | Caching reverse proxy for net/http, backed by a sphere `cache.ByteCache` and `storage.Storage` |
| `captcha` | One-time verification codes (SMS, email) with rate limits and lockout, in process memory |
| `search`, `search/meilisearch` | Typed full-text search port and its Meilisearch driver |
| `mq`, `mq/memory`, `mq/redis` | Typed queue and publish-subscribe contract with in-process and Redis drivers; no acknowledgement or redelivery |
| `taskmanager` | Supervisor for named sphere tasks started and stopped at runtime |
| `scheduler`, `scheduler/cron`, `scheduler/asynq` | Periodic-job and task-queue contract with robfig/cron and hibiken/asynq (Redis) drivers |

Like `golang.org/x`, this module has no release tags. The version is the commit:
`go get` records it in `go.mod` as `v0.0.0-<date>-<hash>`, and any commit may
change an API, so read the diff when you update.

```sh
go get github.com/go-sphere/x@latest    # newest commit on master
go get github.com/go-sphere/x@<commit>  # a specific one
```

`make check` runs tidy-check, lint and tests; `make verify` adds the race
detector.

## License

**x** is released under the MIT license. [See LICENSE](LICENSE) for details.
