package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"gklb_intm126/backend/internal/api"
	"gklb_intm126/backend/internal/auth"
	"gklb_intm126/backend/internal/config"
	"gklb_intm126/backend/internal/db"
	"gklb_intm126/backend/internal/fabric"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	userStore, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("sqlite open error: %v", err)
	}
	defer userStore.Close()

	gw, err := fabric.NewGatewayClient(fabric.GatewayConfig{
		MSPID:         cfg.OrgMSP,
		PeerEndpoint:  cfg.PeerEndpoint,
		GatewayPeer:   cfg.GatewayPeer,
		CertPath:      cfg.CertPath,
		KeyPath:       cfg.KeyPath,
		TLSCertPath:   cfg.TLSCertPath,
		ChannelName:   cfg.ChannelName,
		ChaincodeName: cfg.ChaincodeName,
	})
	if err != nil {
		log.Fatalf("fabric gateway init error: %v", err)
	}
	defer gw.Close()

	authMgr := auth.NewManager(cfg.JWTSecret, cfg.OrgMSP, 24*time.Hour)
	srv := api.NewServer(api.ServerInfo{
		OrgName:       cfg.OrgName,
		OrgMSP:        cfg.OrgMSP,
		PeerOrgMSP:    cfg.PeerOrgMSP,
		ChannelName:   cfg.ChannelName,
		ChaincodeName: cfg.ChaincodeName,
	}, userStore, authMgr, gw, cfg.StaticDir)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("[%s | %s] API listening on :%s (peer=%s channel=%s cc=%s db=%s)",
			cfg.OrgName, cfg.OrgMSP, cfg.Port, cfg.PeerEndpoint, cfg.ChannelName, cfg.ChaincodeName, cfg.DBPath)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
