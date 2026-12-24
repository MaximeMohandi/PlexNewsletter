package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:" + env("PORT", "8787") + "/healthz")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	dir := env("DATA_DIR", "data")
	if err := dropPrivileges(dir); err != nil {
		log.Fatal(err)
	}
	loc, err := time.LoadLocation(env("TZ", "Europe/Paris"))
	if err != nil {
		log.Fatal("TZ inconnu")
	}
	app, err := newApp(dir, loc, time.Now)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go app.run(ctx)

	srv := &http.Server{Addr: ":" + env("PORT", "8787"), Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	log.Printf("MediaHub sur le port %s (simulation : %t)", env("PORT", "8787"), app.live.Load().cfg.DryRun)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
