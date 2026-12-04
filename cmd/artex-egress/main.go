package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Autumn-27/artex/internal/netroute"
)

func main() {
	service := flag.Bool("egress-service", false, "run the mandatory Docker proxy gateway")
	health := flag.Bool("egress-healthcheck", false, "check the Docker proxy gateway")
	flag.Parse()

	if *health {
		if err := netroute.HealthCheck(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if !*service {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := netroute.Serve(ctx); err != nil {
		log.Fatal(err)
	}
}
