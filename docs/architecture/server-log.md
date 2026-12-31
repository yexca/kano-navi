# Server Log

What the server process writes about its failures, and how code reports an
error or guards background work.

## Streams

- Standard output carries the request log: one JSON line per request with its
  normalized route, method, status, duration and response size.
- Standard error carries the failure log: `log/slog` text records with a
  level, a message and named attributes. The startup and command messages
  (`kano-go: …`) and the YouTube push notices are plain lines beside them.

Neither stream has a request ID. A `503` or `500` in the request log and its
cause in the failure log share their time and the error code.

## Records

| Message                     | Level           | Attributes besides `cause`                                |
| --------------------------- | --------------- | --------------------------------------------------------- |
| `workflow step failed`      | `WARN`, `ERROR` | `run`, `workflow`, `step`, `attempt`, `code`, `retryable` |
| `workflow step panicked`    | `ERROR`         | The same, and `stack`                                     |
| `workflow run stopped`      | `WARN`, `ERROR` | `run`, `workflow`                                         |
| `workflow run not settled`  | `ERROR`         | `run`, `workflow`                                         |
| `background loop failed`    | `ERROR`         | `loop`, `suppressed`; `stack` after a panic               |
| `background loop recovered` | `INFO`          | `loop`, `failures`; no `cause`                            |
| `request failed: <code>`    | `ERROR`         | `suppressed`                                              |
| `mcp tool failed: <tool>`   | `ERROR`         | `suppressed`                                              |

Other messages name one operation whose failure changes no answer, such as
`yt-dlp update failed` or `workflow run history label not saved`.

- `workflow step failed` is an error for a storage failure or an unclassified
  one, and a warning for a source's refusal or time limit. Its `code` is the
  step's own; the run history stores `internal` for a code outside its fixed
  list, so the log is where the two are matched.
- A cancellation by an operator, a shutdown or a client that left writes
  nothing.
- A request failure is written once a minute for the same code and cause, a
  background loop's once in ten minutes while it continues. `suppressed`
  counts the records held back since the last one.

## Causes

Stores and steps return sentinel errors (`sqlite.ErrUnavailable`,
`sqlite.ErrSchema`, `workflow.StepError`) whose text is safe for a response.
`internal/fault` keeps what they stand for:

- `fault.Wrap(sentinel, detail, cause)` returns an error whose message,
  `errors.Is` and `errors.As` are the sentinel's. `StepError.Because(cause)`
  does the same for a step. The cause is in neither the message nor the
  unwrap chain, so it reaches no response, stored run or alert, and no caller
  branches on it.
- `fault.Describe(err)` alone prints causes. It returns one line of at most
  600 characters, for the log and the commands' standard error only.
  `fault.As` and `fault.Cancelled` look into causes without showing them, to
  tell a panic or a cancellation apart.
- `fault.Redact` runs on every value the log writes. It keeps an address's
  scheme and host and a path's last element, and removes user information,
  query strings, cookies, authorization values, tokens and named secrets.

Redaction is a safety net. Code that holds a secret or a provider's body
never puts it in an error.

A source client reports a transport failure as a code of its own, without a
cause; the [response captures](../development/security.md#external-request-rules)
hold what the source answered.

`httpx.DatabaseUnavailable`, `httpx.InternalError` and `httpx.Unavailable`
answer a failed console request and log its error; `writeUnavailable` does so
for the public reads. A handler passes its error to them instead of logging.

## Panics

`internal/oplog` contains a panic in work that no request waits for:

- `oplog.Protect` turns a panic in a function into an error that carries the
  stack. A step's panic fails that step with `internal`, without another
  attempt, and the run goes on or ends as for
  [any final failure](workflows/run-execution.md).
- `oplog.Loop` runs the passes of a background loop: the source schedules,
  the live probe, run recovery, lease renewal, run pruning, alerts, YouTube
  push, post warming and the revision stream. A pass that panicked counts as
  failed and the loop goes on. Each pass has its own context, whose end releases a database
  connection the panic left open.

A new goroutine uses one of the two, since an unrecovered panic in it ends
the process. The Go runtime's fatal errors, such as a concurrent map write or
exhausted memory, cannot be recovered; the process prints them to standard
error and exits.
