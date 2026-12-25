// Command booking-app runs a small booking site for one shop.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"time"
	_ "time/tzdata" // time zones for machines that do not have them installed
)

//go:embed web
var webFiles embed.FS

func main() {
	address := flag.String("addr", "localhost:8080", "address to listen on")
	databasePath := flag.String("db", "bookings.db", "SQLite file")
	zone := flag.String("zone", "Asia/Bangkok", "time zone of the shop")
	flag.Parse()

	if err := run(*address, *databasePath, *zone); err != nil {
		log.Fatal(err)
	}
}

func run(address, databasePath, zone string) error {
	location, err := time.LoadLocation(zone)
	if err != nil {
		return err
	}
	store, err := OpenStore(databasePath)
	if err != nil {
		return err
	}
	defer store.Close()

	pages, err := fs.Sub(webFiles, "web")
	if err != nil {
		return err
	}
	app := &App{
		store: store,
		now:   func() time.Time { return time.Now().In(location) },
	}
	server := &http.Server{
		Addr:              address,
		Handler:           app.Routes(pages),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	log.Printf("Open http://%s", address)
	return server.ListenAndServe()
}
