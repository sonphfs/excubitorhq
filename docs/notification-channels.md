# Write a notification channel

A channel lays messages out for one provider and hands them over, such as Telegram or a mail server. This page is for people who add one.

## What a channel does

A channel is a package under `internal/notify/`. It implements one method:

```go
Send(ctx context.Context, m notify.Message) (providerMessageID string, err error)
```

It lays `m.Content` out in the markup of the provider and sends it to `m.Recipient` once. It does not know who is on call, does not write to the database, does not retry and does not keep a queue. The notifier does that:

| The notifier | How |
| --- | --- |
| Tries again | After 2 s, then twice as long each time, up to 5 minutes, or up to 15 s for a page. Never before the time that the provider asked for |
| Gives up a page that is covered | It has reached the person on another paging channel or account, and here 3 tries have failed or one has ended without an answer ([ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md)) |
| Keeps channels apart | Each channel has a loop of its own, so one that hangs does not hold up the others |
| Sends pages first | A page of an escalation goes before notices and messages about alerts without a policy, in the queue of a recipient and among recipients |
| Sends at the same time | Up to 10 messages per replica, each to another recipient, so `Send` must be safe for concurrent use |
| Sets a limit in time | `ctx` ends 15 seconds after the send began, also for the record of the result. Give a request its own limit of 5 seconds. Email has 10, because a mail server often looks into a mail before it accepts it |
| Sends twice in rare cases | If a replica dies after the provider took the message ([ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md)) |

## Requests

Make the HTTP client with `outbound.New` of `internal/platform/outbound`. It does not reach the machine itself, a private network that is not open, or a metadata service, and it follows no redirect ([running](running.md#requests-to-other-machines)). The linter refuses `http.DefaultClient` and `http.Get`. `New` of the channel takes an `outbound.Policy` and passes it on. A test sets `Loopback` in it, to reach its imitation of the provider.

## Errors

Return a `notify.SendError` when the provider refuses a message:

| Case | What to set |
| --- | --- |
| An outage, status 5xx | Nothing: it is tried again |
| No answer in time | `Timeout: true`. The provider may have the message, so another try can send it twice |
| The message can never arrive: the recipient does not exist or has blocked the sender | `Permanent: true`. The escalation then goes to the next step at once |
| Too many messages | `RetryAfter`, with the time that the provider names. SMTP has no field for it, so the email channel looks for it in the text of the answer |
| A wrong password or token | Nothing. An operator can correct it while the message waits |

`Reason` is stored in the database and written to the log. It must not hold a secret. An error of `net/http` contains the URL, so take care if the URL holds a token.

## Content

`notify.Content` has the parts of a message and no markup ([ADR-0017](adr/0017-message-rendering-and-escaping.md)). Write one function that turns it into the format of the provider:

1. Call `Content.Fit` with the size limit of the provider. It cleans every part and cuts what is too long. A refused message is a lost page.
2. Call `Content.Layout` with three functions: for the first line, for what comes from the server and its users, and for what comes from a payload. Each one escapes the text it gets and may add markup around it. The provider must make no mention and no link out of a text from a payload.

`render` in `internal/notify/telegram` and `Render` in `internal/notify/email` are examples.

## Rate limits

A provider can have two limits. For all messages together, declare how fast it takes them, and wrap the channel where the server creates it, in `cmd/excubitor/roles.go`:

```go
notify.Limited(telegram.New(api, token), clock, telegram.Limit)
```

The limit holds for one process. With two replicas the provider can see twice as many messages, so choose a value with some room. After a `RetryAfter` the wrapper leaves that recipient alone, and nobody else.

For the messages to one recipient, add a function such as `telegram.Pace` to `Paces` of the notifier in the same file. It returns the time between two messages and the size of a burst. The notifier keeps a queue for each recipient in the database, so this limit holds for all replicas together, and so does a `RetryAfter`. Without the function a recipient still gets one message at a time.

## Outages

Wrap the channel in `guarded` in `cmd/excubitor/roles.go`, outside of `notify.Limited`. It is a circuit breaker, `notify.Guarded`: after 5 failures in a row, by an outage or a timeout, the messages of this provider are held back for 10 seconds. Then one message tries it. A refusal and a `RetryAfter` show that the provider works, so they do not count. A message that is held back has not been tried, and it is not lost. The state belongs to one process, and the metric `excubitor_channel_circuit_open` shows it.

## Tests

1. Write an imitation of the provider that runs inside a test. `internal/notify/telegram/faketelegram` is an example. A test never contacts a real provider.
2. Run the shared suite against it:

```go
notifytest.Contract(t, func(t *testing.T) notifytest.Provider { ... })
```

The suite checks that a text arrives unchanged, that a long one is cut, that messages can be sent at the same time, that each kind of failure gives the right advice, that `Send` returns when its context ends, and that no error shows the secret.

3. Test the format of the requests in the package itself.
4. Send the 30 texts of `notifytest.Hostile` through the channel with `notifytest.HostileContent`, and check that the imitation shows each as plain text: no mention, no link, no markup and no additional line.

## Checklist

- The package imports only the standard library, `internal/notify` and `internal/platform/outbound`. The linter checks this. A library needs an entry in [dependencies](dependencies.md) and in the linter rule.
- The name of the channel is a value of the column `notification.channel` and a key of `Channels` in `cmd/excubitor/roles.go`.
- If the channel can wake a person, the query `ListPagingMethods` in `internal/store/queries/escalation.sql` has to know its contact methods. Email does not count.
- The settings are in `internal/app/config` and in [running](running.md).
