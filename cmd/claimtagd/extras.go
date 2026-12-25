package main

import (
	"fmt"
	"os"

	"claimtag/internal/broker"
	"claimtag/internal/daemon"
)

var theBroker *broker.Broker

// startExtras starts the parts of the service that sit beside the vault.
func startExtras(srv *daemon.Server, brokerAddr string) error {
	if brokerAddr == "off" {
		return nil
	}
	b, err := broker.Start(srv, broker.Config{Addr: brokerAddr})
	if err != nil {
		return fmt.Errorf("broker: %w", err)
	}
	theBroker = b
	fmt.Fprintf(os.Stderr, "claimtagd broker on http://%s\n", b.Addr())
	return nil
}

func stopExtras() {
	if theBroker != nil {
		theBroker.Close()
	}
}
