// Command export-services-gst-lut-helper is for an Indian agency, studio or
// freelancer that invoices clients abroad.
//
// It does three things that a list of invoices cannot. It checks each invoice
// against the five conditions of section 2(6) of the IGST Act before calling
// it an export of service. It matches foreign inward remittances — the FIRCs
// and bank advices — to the invoices they settle, many to many, and watches
// the two realisation clocks that run from each invoice date. And it builds the
// zero-rated reporting worksheet for GSTR-1 Table 6A and GSTR-3B Table 3.1(b)
// from the same rows, with the warnings next to the figures.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no connection to
// any government portal or bank.
//
// Every period, rate and threshold in it is a parameter the owner sets, not a
// constant. They are the things an authority changes by notification.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./export-services-gst-lut-helper-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("export-services-gst-lut-helper: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Export-of-services GST and LUT helper")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
