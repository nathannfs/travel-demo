# Travel Hub

Keeps a group trip in one place: the itinerary with each city's own time zone, expenses in any currency, and who pays whom at the end.

**Live demo: [travel-demo.nathannfs.com](https://travel-demo.nathannfs.com)** (in Portuguese). "Abrir a demonstração" gives you a private copy with two invented trips, no sign-up. Change anything you like: nobody else sees it, and it is deleted 30 minutes after you stop using it.

![Expenses of a trip: the total in reais, what is left of the budget and each expense with its exchange rate](docs/expenses.png)

One Go binary with the pages, styles and database inside. In the browser tests it used about 16 MB of memory.

## A copy for each visitor

A public demo usually has one shared account, where everybody reads what the last person typed. Here each visitor gets a separate SQLite file.

```mermaid
flowchart LR
    B["Visitor presses<br/>the button"] --> P{Room in the pool?}
    P -- no --> F["Page asking<br/>to try later"]
    P -- yes --> C["New SQLite file<br/>with the sample trips"]
    C --> K["Random secret<br/>in a cookie"]
    K --> R["Every request opens<br/>only that file"]
    R -- "30 minutes idle" --> D[File deleted]
```

- **Robots cost nothing.** Only the button creates a copy, and it is a POST that other sites cannot send.
- **Nobody can use up the space.** There is a limit of copies in total and per address, of rows per trip, and of 2 MB per file.
- **Nobody loses work to a newcomer.** When the pool is full, only a copy idle for five minutes gives way, unless it is the same address asking for more.
- **A copy in use is never deleted.** The pool counts the requests running on each one.

It is all in [`internal/demo/pool.go`](internal/demo/pool.go).

## Money

**No floating point.** Amounts are integer cents and the exchange rate is multiplied as an exact fraction. € 1.10 at 1.15 is R$ 1.265, which rounds to 1.27; plain floating point can land just under the half and give 1.26.

**No cent is lost.** R$ 10.00 among three people is 3.34, 3.33 and 3.33.

**The rate is only digits.** Go's `big.Rat` also reads `1e999999999`, and working that number out would freeze the server. The format is checked before it gets there.

**Who pays whom.** The largest debt meets the largest credit until everybody is even, which takes at most one payment fewer than the number of people. It is not always the fewest possible: finding that is a much harder problem, and for a group of friends the difference is rarely worth it. A test with 500 random trips checks that everybody ends at zero.

**Families settle as one.** A couple shares a wallet, so what they owe each other never shows up as a payment. Below, Davi owes money and Ana is owed more, so the Lima family only receives.

![Who pays whom: two payments settle a trip of four people, two of them in the same family](docs/settle-up.png)

## Time

A ticket says 22:20 in São Paulo and 13:05 in Lisbon, so that is what is stored: the local time and the zone of each end. The order of the timeline and the length of a flight come from the real instants. That is also how it catches an arrival that looks later on paper but comes before the departure.

![Itinerary: a flight that leaves São Paulo at 22:20 and lands in Lisbon at 13:05 the next day takes 11h45](docs/itinerary.png)

## Run it

You need Go 1.27.

```sh
git clone https://github.com/nathannfs/travel-hub.git
cd travel-hub
TRAVELHUB_INSECURE=1 go run ./cmd/travelhub    # http://127.0.0.1:8080
go test ./...
node --test internal/web/jstest/*.cjs          # date and number typing, needs Node
```

`TRAVELHUB_INSECURE` allows cookies without HTTPS and is only for your own machine. With Docker:

```sh
docker build -t travel-hub .
docker run --rm -p 8080:8080 -e TRAVELHUB_INSECURE=1 travel-hub
```

## Where things are

| Folder | What it does |
| --- | --- |
| [`internal/itinerary`](internal/itinerary) | Timeline, expenses, split and settlements |
| [`internal/trip`](internal/trip) | The trip itself |
| [`internal/demo`](internal/demo) | Visitors' copies and the sample trips |
| [`internal/web`](internal/web) | Pages, forms and security headers |
| [`internal/db`](internal/db) | Schema and SQLite settings |

## Stack

Go's standard library for the server and the templates, [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) (SQLite without C), [htmx](https://htmx.org) for the dialogs, and plain CSS and JavaScript with no build step. The forms also work without JavaScript. The font is [Inter](https://rsms.me/inter/) and the icons are from [Lucide](https://lucide.dev).

## What is not here

- Accounts. This is the demo of a private app, and nothing typed here is kept.
- Exchange rates are typed by hand, not looked up.
- Expenses are split in equal parts, with no percentages.
- Copies live in one server's memory and temporary folder, so a restart clears them and it does not scale to two servers.

## License

[MIT](LICENSE). The Inter font, the Lucide icons and htmx keep their own licenses, in [`licenses`](licenses).
