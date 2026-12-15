package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"arion.local/desktop/bootstrap"
	"arion.local/desktop/infrastructure/diagnostics"
	"arion.local/desktop/infrastructure/memorymcp"
	"arion.local/desktop/internal/center"
	"github.com/egoist/mygo"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := serveMemoryMCP(); err != nil {
			log.Fatalf("application failed code=%s", diagnostics.Failure(err))
		}
		return
	}
	if handled, err := mygo.HandleNotificationRegistration(); handled || err != nil {
		if err != nil {
			log.Fatalf("notification registration failed code=%s", diagnostics.Failure(err))
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--print-center-profile" {
		profile, err := center.Load()
		if err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(struct {
			Profile     center.Profile `json:"profile"`
			Fingerprint string         `json:"fingerprint"`
		}{profile, profile.Fingerprint()}); err != nil {
			log.Fatal(err)
		}
		return
	}
	// Environment overrides exist for isolated E2E profiles only.
	app, err := bootstrap.New(bootstrap.Options{
		DataDir:        os.Getenv("ARION_DATA_DIR"),
		E2EControl:     os.Getenv("ARION_E2E_CONTROL"),
		Offline:        os.Getenv("ARION_OFFLINE") == "1",
		SkipOnboarding: os.Getenv("ARION_E2E_CONTROL") != "",
	})
	if err != nil {
		log.Fatalf("application failed code=%s", diagnostics.Failure(err))
	}
	if err := app.Run(); err != nil {
		log.Fatalf("application failed code=%s", diagnostics.Failure(err))
	}
}

func serveMemoryMCP() error {
	dir := os.Getenv("ARION_DATA_DIR")
	if dir == "" {
		var err error
		dir, err = bootstrap.DefaultDataDir()
		if err != nil {
			return err
		}
	}
	path, err := memorymcp.SocketPath(dir)
	if err != nil {
		return err
	}
	return memorymcp.ServeStdio(context.Background(), os.Stdin, os.Stdout, memorymcp.SocketCaller(path))
}
