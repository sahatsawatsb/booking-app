# Booking app

A small booking site for one shop. Customers pick a service, a day and a free time, and two people can never get the same time.

![Booking form with services, a date, free times and contact details](docs/booking.png)

## What it does

- Shows only the times that fit the service, the opening hours and the other bookings
- Refuses a double booking even when both people press Book at the same moment. A test sends 30 requests at once and checks that exactly one gets the time
- Gives each customer a private code to cancel with
- Runs as one program with one SQLite file, so it needs no separate database server

## Run it

You need Go 1.26 or later.

```sh
go run .
```

Then open http://localhost:8080. Use `-addr`, `-db` and `-zone` to change the address, the database file and the shop's time zone.

`go test ./...` runs the tests.

## API

| Request | What it does |
|---|---|
| `GET /api/services` | Lists the services and the dates that can be booked |
| `GET /api/slots?service=haircut&date=2026-03-14` | Lists the free times |
| `POST /api/bookings` | Books a time, or returns 409 if it is taken |
| `DELETE /api/bookings/{code}` | Cancels a booking |

## How double bookings are prevented

Checking for a free time and then saving leaves a gap in which someone else can book. Here the check and the insert are one SQL statement in [store.go](store.go), so the database decides who was first.

## Limits

This is a sample. A real shop would also need a staff page with a login, messages to customers, and a limit on how often one visitor can book. The services and opening hours are set in [schedule.go](schedule.go), and the shop is made up.

Built with Go's standard library, SQLite, and plain HTML, CSS and JavaScript.
