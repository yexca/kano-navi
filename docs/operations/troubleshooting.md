# Troubleshooting

| Symptom                                  | Checks and recovery                                                                                                                                                                                                                                                  |
| ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Server refuses startup                   | Check APP_MODE, production ADMIN_PASSWORD length and the ADMIN_TOTP_SECRET and ADMIN_TRUSTED_PROXIES formats. Authentication is validated before SQLite opens; a console one-time code that LLM_SECRETS_KEY cannot open also refuses startup (`kano-go totp-reset`). |
| Start refused, upgrade not backed up     | The message names the reason, usually a full disk or an unwritable data/database/. Fix it and start again; the database is unchanged ([Backup before an upgrade](database.md#backup-before-an-upgrade)).                                                             |
| `kano-go: database unavailable`          | The rest of the line names the reason, such as a file that is not a database, a newer schema or a refused permission. Restore a backup of a damaged file ([Database operations](database.md)).                                                                       |
| A page or the console answers 503 or 500 | Read the [server log](#server-log) at the time of the request; `request failed` names the cause of the code the response shows.                                                                                                                                      |
| A step failed with `internal`            | Search the [server log](#server-log) for the run ID. The record gives the step's own code and the cause, with a stack when the step panicked.                                                                                                                        |
| Admin login answers too many attempts    | Wait five minutes. Behind a reverse proxy, list it in ADMIN_TRUSTED_PROXIES so failures are counted per client rather than for every login through the proxy ([Reverse proxy](docker.md#reverse-proxy)).                                                             |
| Fresh board has no posts or providers    | Expected initialization. Configure providers and the model queues in /admin, then use Run now or enable a timer on the Sources page.                                                                                                                                 |
| Stale data after a failed run            | Inspect guarded sync history; the previous snapshot is retained. Check source coverage and request budgets.                                                                                                                                                          |
| Date range returns partial coverage      | Check source credential-availability flags and pagination budgets. Public timeline/RSS coverage cannot expand to a full archive.                                                                                                                                     |
| Source timer does not run                | Check `WORKFLOW_SCHEDULER_ENABLED`, the `SKIP_*` flags, the next run on the Sources page, and the single-flight queue. The API process must remain running.                                                                                                          |
| Schedule extraction skipped              | Check queue ordering, keyed provider capabilities, stage flags, and ready cached images. Pending images are not reduced to text-only input.                                                                                                                          |
| Model provider cannot connect            | Inspect sanitized admin status. Loopback and link-local provider origins are rejected; local-network ones are allowed; redirects are blocked.                                                                                                                        |
| Media returns 404                        | Verify a ready database row and a contained cache path. Missing bytes do not trigger an external browser fetch.                                                                                                                                                      |
| Admin session disappears                 | Sessions are in memory and expire on restart. Log in again.                                                                                                                                                                                                          |
| HTTPS admin mutation rejected            | Preserve Sec-Fetch-Site and forwarded protocol; non-browser Origin checks need the public Host.                                                                                                                                                                      |
| Development container uses old API code  | Restart the development Compose service. Rebuild and renew anonymous dependency volumes after lockfile changes.                                                                                                                                                      |

Use controlled error codes and synthetic reproduction records in public issues.
Never paste secrets, raw provider responses, databases, or deployment paths.

## Server Log

The server writes its failures to standard error and its requests to standard
output; Docker keeps both:

```bash
docker compose logs --since 1h kano | grep -E 'level=(WARN|ERROR)|kano-go:'
```

A request record and its failure record share their time and error code. A
failure that continues is written at intervals with the number of records held
back in `suppressed`, so one record can stand for many requests. The records
and their limits are listed in
[Server log](../architecture/server-log.md#records). They leave out
credentials, query strings and directories, but name accounts, hosts and run
IDs: check them before sharing.

## Related Docs

- [Reliability](reliability.md)
- [Configuration](configuration.md)
- [Database operations](database.md)
- [Docker](docker.md)
- [Security](security.md)
