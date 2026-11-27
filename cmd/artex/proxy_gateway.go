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

var (
	proxyGatewayService = flag.Bool("egress-service", false, "run the mandatory Docker proxy gateway")
	proxyGatewayHealth  = flag.Bool("egress-healthcheck", false, "check the Docker proxy gateway")
)

// A single hook keeps proxy boot and capability handling out of upstream main.
func runProxyGateway() (handled bool, code int) {
	if *proxyGatewayHealth {
		if err := netroute.HealthCheck(); err != nil {
			log.Print(err)
			return true, 1
		}
		return true, 0
	}
	if *proxyGatewayService {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := netroute.Serve(ctx); err != nil {
			log.Print(err)
			return true, 1
		}
		return true, 0
	}
	if err := netroute.LockdownBackend(); err != nil {
		log.Print(err)
		return true, 1
	}
	return false, 0
}
