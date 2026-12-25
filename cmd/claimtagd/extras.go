package main

import (
	"fmt"
	"os"

	"claimtag/internal/broker"
	"claimtag/internal/daemon"
)

var (
	theBroker   *broker.Broker
	thePGBroker *broker.PGBroker
)

// startExtras starts the parts of the service that sit beside the vault.
func startExtras(srv *daemon.Server, brokerAddr, pgAddr string) error {
	if brokerAddr != "off" {
		b, err := broker.Start(srv, broker.Config{Addr: brokerAddr})
		if err != nil {
			return fmt.Errorf("broker: %w", err)
		}
		theBroker = b
		fmt.Fprintf(os.Stderr, "claimtagd broker on http://%s\n", b.Addr())
	}
	if pgAddr != "off" {
		b, err := broker.StartPG(srv, broker.PGConfig{Addr: pgAddr})
		if err != nil {
			stopExtras()
			return fmt.Errorf("postgres broker: %w", err)
		}
		thePGBroker = b
		fmt.Fprintf(os.Stderr, "claimtagd postgres broker on %s\n", b.Addr())
	}
	return nil
}

func stopExtras() {
	if theBroker != nil {
		theBroker.Close()
	}
	if thePGBroker != nil {
		thePGBroker.Close()
	}
}
