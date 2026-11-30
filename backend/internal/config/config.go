package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port          string
	OrgName       string
	OrgMSP        string
	PeerOrgMSP    string
	ChannelName   string
	ChaincodeName string
	PeerEndpoint  string
	GatewayPeer   string
	CertPath      string
	KeyPath       string
	TLSCertPath   string
	DBPath        string
	JWTSecret     string
	StaticDir     string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:          envOrDefault("PORT", "8080"),
		OrgName:       envOrDefault("ORG_NAME", "TelephelyBudapest"),
		OrgMSP:        envOrDefault("ORG_MSP", "TelephelyBudapestMSP"),
		PeerOrgMSP:    envOrDefault("PEER_ORG_MSP", "TelephelyGyorMSP"),
		ChannelName:   envOrDefault("CHANNEL_NAME", "autopartchannel"),
		ChaincodeName: envOrDefault("CHAINCODE_NAME", "autoparts"),
		PeerEndpoint:  envOrDefault("PEER_ENDPOINT", "dns:///peer0.telephelybudapest.example.com:7051"),
		GatewayPeer:   envOrDefault("GATEWAY_PEER", "peer0.telephelybudapest.example.com"),
		CertPath:      strings.TrimSpace(os.Getenv("CERT_PATH")),
		KeyPath:       strings.TrimSpace(os.Getenv("KEY_PATH")),
		TLSCertPath:   strings.TrimSpace(os.Getenv("TLS_CERT_PATH")),
		DBPath:        envOrDefault("DB_PATH", "/data/users.db"),
		JWTSecret:     strings.TrimSpace(os.Getenv("JWT_SECRET")),
		StaticDir:     strings.TrimSpace(os.Getenv("STATIC_DIR")),
	}
	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET environment variable is required")
	}
	if cfg.CertPath == "" || cfg.KeyPath == "" || cfg.TLSCertPath == "" {
		return nil, fmt.Errorf("CERT_PATH, KEY_PATH, and TLS_CERT_PATH environment variables are required")
	}
	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
