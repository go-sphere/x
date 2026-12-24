# go-sphere/x

Supplementary packages for [sphere](https://github.com/go-sphere/sphere), kept
outside the framework module because their APIs are less stable or serve
narrower use cases. They build on sphere's public interfaces; nothing here is
covered by sphere's compatibility checks.

| Package | Purpose |
|---|---|
| `reverseproxy` | Caching reverse proxy for net/http, backed by a sphere `cache.ByteCache` and `storage.Storage` |
| `captcha` | One-time verification codes (SMS, email) with rate limits and lockout, in process memory |
| `search`, `search/meilisearch` | Typed full-text search port and its Meilisearch driver |
| `mq`, `mq/memory`, `mq/redis` | Typed queue and publish-subscribe contract with in-process and Redis drivers; no acknowledgement or redelivery |
| `taskmanager` | Supervisor for named sphere tasks started and stopped at runtime |
| `scheduler`, `scheduler/cron`, `scheduler/asynq` | Periodic-job and task-queue contract with robfig/cron and hibiken/asynq (Redis) drivers |

```sh
go get github.com/go-sphere/x
```

`make check` runs tidy-check, lint and tests; `make verify` adds the race
detector.
