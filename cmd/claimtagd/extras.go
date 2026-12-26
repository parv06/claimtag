package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"claimtag/internal/broker"
	"claimtag/internal/daemon"
)

var (
	theBroker   *broker.Broker
	thePGBroker *broker.PGBroker
)

// extras are the options of the parts that sit beside the vault.
type extras struct {
	broker, pg   string // an address, or "off"
	brokerSocket string // a path, "auto" or "off"
	gates        gateList
	gateKeys     string // whose keys the gates pass on: broker.KeysUsual and so on
	gateWeb      string // whether a service may go out by itself: broker.WebUsual and so on
}

// gateList is the option --gate, which may be given several times.
type gateList struct {
	off   bool
	given []broker.GateSpec
}

func (g *gateList) String() string { return "" }

func (g *gateList) Set(text string) error {
	if text == "off" {
		g.off = true
		return nil
	}
	spec, err := broker.ParseGate(text)
	if err != nil {
		return err
	}
	for _, other := range g.given {
		if other.Name == spec.Name {
			return errors.New("two gates cannot have the name " + spec.Name)
		}
	}
	g.given = append(g.given, spec)
	return nil
}

// all returns the gates to open. "off" closes the ones the program knows by
// itself, and the ones that were named stay.
func (g *gateList) all() []broker.GateSpec { return broker.MergeGates(!g.off, g.given) }

// socketFor returns the path of the broker's socket, and makes the folder it
// stands in: "share", next to the vault's own socket. Windows has no container
// that could be given one.
func (e *extras) socketFor(srv *daemon.Server, vaultSocket string) (string, error) {
	switch {
	case e.brokerSocket == "off", e.brokerSocket == "auto" && runtime.GOOS == "windows":
		return "", nil
	case e.brokerSocket == "auto":
		dir := filepath.Join(filepath.Dir(vaultSocket), "share")
		return filepath.Join(dir, "broker.sock"), srv.ShareFolder(dir)
	}
	return e.brokerSocket, nil
}

// startExtras starts the parts of the service that sit beside the vault.
func startExtras(srv *daemon.Server, e *extras, vaultSocket string) error {
	if e.gateKeys != broker.KeysUsual && e.gateKeys != broker.KeysAny && e.gateKeys != broker.KeysVault {
		return errors.New("--gate-keys takes 'any' or 'vault'")
	}
	if e.gateWeb != broker.WebUsual && e.gateWeb != broker.WebOn && e.gateWeb != broker.WebOff {
		return errors.New("--gate-web takes 'on' or 'off'")
	}
	if e.broker != "off" {
		sock, err := e.socketFor(srv, vaultSocket)
		if err != nil {
			return fmt.Errorf("the folder of the broker's socket: %w", err)
		}
		b, err := broker.Start(srv, broker.Config{Addr: e.broker, Socket: sock, Gates: e.gates.all(), GateKeys: e.gateKeys, GateWeb: e.gateWeb,
			// The same two switches as the hooks and the scanner have.
			GateKnownOnly: os.Getenv("CLAIMTAG_HIDE_UNKNOWN") == "off", GatePersonal: os.Getenv("CLAIMTAG_PERSONAL") == "on"})
		if err != nil {
			return fmt.Errorf("broker: %w", err)
		}
		theBroker = b
		fmt.Fprintf(os.Stderr, "claimtagd broker on http://%s\n", b.Addr())
	}
	if e.pg != "off" {
		b, err := broker.StartPG(srv, broker.PGConfig{Addr: e.pg})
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
