package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"seve/internal/catalog"
	cataloghttp "seve/internal/catalog/httpapi"
	"seve/internal/discovery"
	discoveryhttp "seve/internal/discovery/httpapi"
	"seve/internal/identity"
	identityhttp "seve/internal/identity/httpapi"
	"seve/internal/notification"
	"seve/internal/platform"
	"seve/internal/postgres"
	pgcatalog "seve/internal/postgres/catalog"
	pgdiscovery "seve/internal/postgres/discovery"
	pgidentity "seve/internal/postgres/identity"
	pgmail "seve/internal/postgres/notification"
	pgscheduling "seve/internal/postgres/scheduling"
	"seve/internal/scheduling"
	schedhttp "seve/internal/scheduling/httpapi"
	"seve/specs/001-service-booking/contracts"
)

func main() {
	cfg, err := platform.Load()
	if err != nil {
		slog.Error("config", "err", err.Error())
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx := context.Background()
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database", "err", err.Error())
		os.Exit(1)
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		log.Error("migrate", "err", err.Error())
		os.Exit(1)
	}
	ids := platform.RandomGenerator{}
	clock := platform.SystemClock{}
	accountsRepo := pgidentity.New(pool)
	catalogs := catalog.NewService(pgcatalog.New(pool), ids)
	smtp := notification.NewSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom)
	schedules := scheduling.NewService(pgscheduling.New(pool), pgcatalog.NewReader(pool), clock, ids, reminderSender{sender: smtp})
	accounts := identity.NewService(accountsRepo, clock, ids, accountsRepo, cfg.SessionLifetime, cfg.ResetLifetime, schedules)
	found := discovery.NewService(pgdiscovery.New(pool))
	srv := platform.New(log, cfg.CORSOrigins)
	if err := srv.MountDocs(contracts.OpenAPI); err != nil {
		log.Error("docs", "err", err.Error())
		os.Exit(1)
	}
	identityhttp.Register(srv.V1(), accounts)
	cataloghttp.Register(srv.V1(), catalogs, catalogAuth{accounts: accounts})
	schedhttp.Register(srv.V1(), schedules, schedulingAuth{accounts: accounts})
	discoveryhttp.Register(srv.V1(), found)
	poller := notification.NewPoller(pgmail.New(pool), smtp, nil)
	go poller.Run(context.Background())
	go schedules.RunReminders(context.Background())
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("listen", "err", err.Error())
		os.Exit(1)
	}
}
