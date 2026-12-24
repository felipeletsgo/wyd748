# Donate payments

Classification: `EXTENSAO_COORDENADA` v1 (2026-12-23). This document owns orders, provider events, reversals and debts.
The [premium shop](premium-shop.md#state) owns the balance and its use.

**Status.** On the test server since 2026-12-24, but off. No real or sandbox payment was made.

## Parts

| Part | Role | Secrets |
| --- | --- | --- |
| Website page `/donate` and `/pt/donate` | Shows packages, starts an order and shows its state | None |
| `wyd-player-api` | Records an order for the signed-in account | None of the provider |
| `wyd-payment-api` | Sets the price, creates the checkout, reads the provider and writes the credit | Provider key and optional webhook secret |
| Game server | Applies the credit or reversal to the balance once | None of the provider |

The two APIs share only the database. The player API cannot set a price, confirm a payment or write a credit.
The payment process uses the role `wyd_payment`, which cannot read or change an account.

## Order

Table `payment_orders`, schema version 26. The database function `wyd_request_payment_order(account, package, locale)` creates each order.
It refuses an unknown account, a third unfinished order, and more than 10 orders in 24 hours.

| State | Meaning | Player action |
| --- | --- | --- |
| `requested` | The checkout does not exist yet | Wait |
| `open` | The checkout accepts a payment for 1 hour | Pay |
| `paid` | The provider confirmed the full payment | Receive the Donate in the game |
| `expired` | The checkout ended without a payment | Start a new order |
| `failed` | The package is unknown or the provider refused the order | Start a new order |
| `review` | The provider answer does not agree with the order | Contact the staff |

- The payment process fixes the price, currency, Donate amount and mode before it calls the provider.
  A later change of the package file never changes an existing order.
- An expired order becomes `paid` if the provider reports a late payment.
- A partial payment does not exist: the checkout accepts only the full amount.
- A `requested` order without a checkout after 15 minutes becomes `failed`.
- If the answer with the checkout address was lost, a paid event for the order supplies its session ID.

### Order in review

The economy audit reports each order in `review` until it agrees again. The process repeats the check each hour, and each day after three days.
Read the difference before you act:

```sql
SELECT order_id, account_key, problem, amount, currency, donate, session_id, payment_intent FROM payment_orders WHERE state = 'review';
```

Compare the order with the provider dashboard. Refund the player there, or give a staff credit with the order ID in the reason.
Then close the order as the database owner. A new provider event opens it again.

```sql
UPDATE payment_orders SET state = 'failed', next_check_at = NULL WHERE order_id = '<id>' AND state = 'review';
```

## Settlement

The webhook is only a verified signal. It never gives a credit from its own content.

1. The payment process verifies the signature of the unchanged body and a maximum age of five minutes.
2. It stores the event once and requests a check of the order.
3. A single loop reads the checkout, the refunds and the disputes from the provider API.
4. It compares mode, order ID, session ID, currency and amount. A difference selects `review` and gives nothing.
5. In one transaction, it locks the order and calculates the Donate that the order must have given.
   It then writes one row in `donate_credits` with the difference to the rows that exist.

Repeated, reordered, delayed and lost events therefore give the same result.

The webhook is optional. The loop checks an open order each 10 seconds at first, and later at intervals of 5% of its age, up to one hour.
It checks a paid order each hour at first, and later at intervals of 5% of its age, up to one day, for 200 days.
Without a webhook, a payment therefore appears after about 10 seconds to 3 minutes, and a dispute after one hour to one day.
New orders come before the later checks of paid orders. A failed answer of the provider delays one order by at most one minute.

**Rule.** For each paid order, the sum of its `donate_credits` equals `donate - reversed_donate`.
The [economy audit](../server/operations.md#economy-audit-and-alerts) checks this rule in the game process and sends an alert.

## Reversal and debt

A refund or dispute writes a negative row in `donate_credits`. Only a row with an order can be negative.

- A full reversal removes all the Donate of the order. A partial reversal removes the proportional part, rounded up.
- Refunds with the state `failed` or `canceled` do not count. An inquiry (`warning_*`) and a won dispute do not count.
- A dispute counts from its start, because the provider withdraws the money then. A won dispute gives the Donate back.
- An account deletion also deletes its credits. A later check of its paid order selects `review`.
  A new account with the same name receives nothing from the earlier order.
- The game removes the available balance first. The rest becomes `Account.DonateDebt`.
- Each later credit or Wyden coin pays the debt first. A positive balance and a debt therefore never exist together.
- The game never removes an item and never blocks the account automatically.
  Use the [economy history](../server/staff-operations.md) to trace purchased items.

Decision D5 of the [launch plan](../launch-plan.md) can select a stricter rule.

## Website API

Player API, with the session, origin and CSRF rules of the other player routes:

| Route | Answer |
| --- | --- |
| `POST /api/player/v1/orders` `{package, locale}` | 201 `{version:1, order}`. 401 without a session, 422 for invalid input, 429 at an order limit |
| `GET /api/player/v1/orders` | 200 `{version:1, orders:[order]}`, the newest 20 orders of the account |

`order` is `{id, package, state, donate, reversedDonate, amount, currency, checkoutUrl, createdAt, paidAt?}`.
`amount` uses the smallest currency unit. `donate`, `amount` and `currency` are zero or empty in the state `requested`.
`checkoutUrl` has a value only in the state `open`.

Payment API:

| Route | Answer |
| --- | --- |
| `GET /api/payment/v1/packages` | 200 `{version:1, test, currency, packages:[{id, donate, amount}]}` |
| `POST /api/payment/v1/stripe` | 200 after a verified event, 400 for an invalid signature, 503 when the database is unavailable |

The page treats every other answer of the packages route as "payments unavailable".
The page polls `GET /orders` each two seconds until the new order leaves `requested`, and then opens `checkoutUrl`.
The provider returns the browser to `/donate/?order=<id>` or `/pt/donate/?order=<id>`.
The return page only reads the order. It never confirms a payment.

## Configuration

The process does not start with a missing or invalid value. The owner enters each secret. Never put one in Git, a prompt or a log.

| Variable or argument | Value |
| --- | --- |
| `WYD_PAYMENT_DATABASE_URL` | Role `wyd_payment` |
| `WYD_STRIPE_KEY` | `rk_test_`, `rk_live_`, `sk_test_` or `sk_live_`. Prefer a restricted key |
| `WYD_STRIPE_WEBHOOK_SECRET` | `whsec_` value, or empty without a webhook. The route then returns 404 |
| `WYD_PAYMENT_MODE` | `test` or `live`. It must agree with the key |
| `WYD_PAYMENT_TEST_ACCOUNTS` | Account names, separated by commas. Mandatory in test mode |
| `-addr` | Loopback listener, `127.0.0.1:8084` |
| `-origin` | Public HTTPS origin |
| `-packages` | JSON file: `{"version":1,"currency":"brl","packages":[{"id":"d1000","donate":1000,"amount":1000}]}` |

Test cards are public. In test mode, only the listed accounts can receive Donate. Every other order fails.
A process ignores the orders of the other mode.

A leaked database password of `wyd_payment` can still change orders and give Donate through them. It cannot reach items, accounts or the ledger.
Replace it with the [enable script](../server/public-launch.md#payment-service), which also installs the service.

**Shared provider account.** The owner decided on 2026-12-23 to use the account, key and webhook of another project.
One provider webhook delivers to one address, so its events do not reach this service. This service then works without a webhook.
Each checkout has the metadata `application=wyd`. The other project must ignore every checkout without its own mark. This service refuses a checkout without the mark `wyd`.
Both projects also share the rate limit, and a suspension of the account stops both.

**Packages.** The owner approved these prices on 2026-12-24. [`payment-packages.json`](../../tools/deployment/vps/payment-packages.json) owns the values.

| Package | Price | Donate | Bonus |
| --- | ---: | ---: | ---: |
| `d100` | R$ 10 | 100 | 0% |
| `d275` | R$ 25 | 275 | 10% |
| `d600` | R$ 50 | 600 | 20% |

The checkout accepts cards and Pix. Enable both methods in the provider dashboard. Pix requires the currency `brl`.

Permissions of a restricted key: write Checkout Sessions; read PaymentIntents, Charges, Refunds and Disputes. Nothing else.

Events for a webhook of this service: `checkout.session.completed`, `checkout.session.async_payment_succeeded`,
`checkout.session.async_payment_failed`, `checkout.session.expired`, `charge.refunded`, `refund.updated`, `refund.failed`,
`charge.dispute.created`, `charge.dispute.updated`, `charge.dispute.closed`,
`charge.dispute.funds_withdrawn` and `charge.dispute.funds_reinstated`.

Cloudflare must not show a challenge on `POST /api/payment/v1/stripe`.

## Pending

- Sandbox payment, refund and dispute with the account of the owner. This also verifies the signature format against the provider.
- Written acceptance of this private server by the provider, prices, purchase terms and refund policy.
- One approved live payment and one refund before opening.
