package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/healtmonitor/internal/handler"
	"github.com/healtmonitor/internal/register"
	"github.com/urfave/cli/v2"
	"github.com/urfave/cli/v2/altsrc"
)

func main() {
	app := &cli.App{
		Name:   "healthmonitor",
		Usage:  "A tool to monitor the health of services",
		Flags:  GlobalFlags,
		Action: cmdStartFn,
	}

	err := app.Run(os.Args)
	if err != nil {
		log.Fatal(err)
	}
}

var GlobalFlags = []cli.Flag{
	altsrc.NewDurationFlag(&cli.DurationFlag{
		Name:  "ping-interval",
		Usage: "Interval between health checks (e.g., '30s', '1m')",
		Value: 5 * time.Second,
	}),
	altsrc.NewDurationFlag(&cli.DurationFlag{
		Name:  "worker-count",
		Usage: "Number of concurrent workers for probing devices",
		Value: 10,
	}),
	altsrc.NewStringFlag(&cli.StringFlag{
		Name:    "web-bind",
		Value:   ":8080",
		EnvVars: []string{"WEB_BIND"},
		Usage:   "Webserver bind address. Format host:port. If host is omited, all interfaces are bound",
	}),
	altsrc.NewStringFlag(&cli.StringFlag{
		Name:    "redis-addr",
		Value:   ":6379",
		EnvVars: []string{"REDIS_ADDR"},

		Usage: "Address of the Redis server. Format host:port",
	}),
}

var once sync.Once

func cmdStartFn(c *cli.Context) error {
	interval := c.Duration("ping-interval")
	webAddr := c.String("web-bind")
	redisAddr := c.String("redis-addr")
	workerCount := c.Int("worker-count")
	ctx, cancel := context.WithCancel(c.Context)
	defer cancel()

	// Handle OS signals for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Received shutdown signal")
		cancel()
	}()

	logger := log.Default()

	reg, err := register.NewRegister(ctx, interval, redisAddr, logger, workerCount)
	if err != nil {
		panic("failed to create register: " + err.Error())
	}
	once.Do(func() {
		reg.Probe(ctx)
	})
	h := handler.NewHandler(reg, logger)
	return h.ListenAndStart(ctx, webAddr)
}
