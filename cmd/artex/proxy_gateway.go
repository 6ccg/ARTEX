package main

import (
	"log"

	"github.com/Autumn-27/artex/internal/netroute"
)

// A single hook keeps backend capability lockdown out of upstream main.
func runProxyGateway() (handled bool, code int) {
	if err := netroute.LockdownBackend(); err != nil {
		log.Print(err)
		return true, 1
	}
	return false, 0
}
