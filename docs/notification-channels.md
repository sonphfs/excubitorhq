# Write a notification channel

A channel hands finished messages to one provider, such as Telegram or a mail server. This page is for people who add one.

## What a channel does

A channel is a package under `internal/notify/`. It implements one method:

```go
Send(ctx context.Context, m notify.Message) (providerMessageID string, err error)
```

It sends `m.Text` to `m.Recipient` once. It does not know who is on call, does not write to the database, does not retry and does not keep a queue. The notifier does that:

| The notifier | How |
| --- | --- |
| Tries again | After 2 s, then twice as long each time, up to 5 minutes. Never before the time that the provider asked for |
| Sends at the same time | Up to 10 messages per replica, so `Send` must be safe for concurrent use |
| Sets a limit in time | `ctx` ends 30 seconds after the send began, also for the record of the result. Give a request its own limit of 10 seconds |
| Sends twice in rare cases | If a replica dies after the provider took the message ([ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md)) |

## Errors

Return a `notify.SendError` when the provider refuses a message:

| Case | What to set |
| --- | --- |
| An outage, a timeout, status 5xx | Nothing: it is tried again |
| The message can never arrive: the recipient does not exist or has blocked the sender | `Permanent: true`. The escalation then goes to the next step at once |
| Too many messages | `RetryAfter`, with the time that the provider names |
| A wrong password or token | Nothing. An operator can correct it while the message waits |

`Reason` is stored in the database and written to the log. It must not hold a secret. An error of `net/http` contains the URL, so take care if the URL holds a token.

If a text is too long for the provider, cut it. A refused message is a lost page.

## Rate limits

Declare how fast the provider takes messages, and wrap the channel where the server creates it, in `cmd/excubitor/roles.go`:

```go
notify.Limited(telegram.New(api, token), clock, telegram.Limit)
```

The limit holds for one process. With two replicas the provider can see twice as many messages, so choose a value with some room. After a `RetryAfter` the wrapper leaves that recipient alone, and nobody else.

## Tests

1. Write an imitation of the provider that runs inside a test. `internal/notify/telegram/faketelegram` is an example. A test never contacts a real provider.
2. Run the shared suite against it:

```go
notifytest.Contract(t, func(t *testing.T) notifytest.Provider { ... })
```

The suite checks that a text arrives unchanged, that a long one is cut, that messages can be sent at the same time, that each kind of failure gives the right advice, that `Send` returns when its context ends, and that no error shows the secret.

3. Test the format of the requests in the package itself.

## Checklist

- The package imports only the standard library and `internal/notify`. The linter checks this. A library needs an entry in [dependencies](dependencies.md) and in the linter rule.
- The name of the channel is a value of the column `notification.channel` and a key of `Channels` in `cmd/excubitor/roles.go`.
- If the channel can wake a person, the query `ListPagingMethods` in `internal/store/queries/escalation.sql` has to know its contact methods. Email does not count.
- The settings are in `internal/app/config` and in [running](running.md).
