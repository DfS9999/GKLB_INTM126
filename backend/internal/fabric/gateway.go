package fabric

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/hash"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

// RepairEvent mirrors the chaincode's RepairEvent JSON schema.
type RepairEvent struct {
	Action      string `json:"action"`
	Description string `json:"description"`
	PerformedBy string `json:"performedBy"`
	OrgMSP      string `json:"orgMsp"`
}

// AutoPart mirrors the chaincode's single AutoPart JSON schema.
type AutoPart struct {
	TypeID           string      `json:"typeId"`
	ElementID        string      `json:"elementId"`
	OwnerOrg         string      `json:"ownerOrg"`
	MileageKm        int         `json:"mileageKm,omitempty"`
	FuelType         string      `json:"fuelType,omitempty"`
	GearCount        int         `json:"gearCount,omitempty"`
	TransmissionType string      `json:"transmissionType,omitempty"`
	BrakeType        string      `json:"brakeType,omitempty"`
	PadThicknessMM   int         `json:"padThicknessMm,omitempty"`
	LastEvent        RepairEvent `json:"lastEvent"`
	UpdatedAt        string      `json:"updatedAt"`
}

// HistoryRecord mirrors the chaincode's HistoryRecord JSON schema.
type HistoryRecord struct {
	TxID      string    `json:"txId"`
	Timestamp string    `json:"timestamp"`
	IsDelete  bool      `json:"isDelete"`
	Record    *AutoPart `json:"record"`
}

type RegisterPartInput struct {
	TypeID           string `json:"typeId"`
	ElementID        string `json:"elementId"`
	MileageKm        int    `json:"mileageKm"`
	FuelType         string `json:"fuelType"`
	GearCount        int    `json:"gearCount"`
	TransmissionType string `json:"transmissionType"`
	BrakeType        string `json:"brakeType"`
	PadThicknessMM   int    `json:"padThicknessMm"`
	Description      string `json:"description"`
	PerformedBy      string `json:"-"`
}

type RecordRepairInput struct {
	TypeID      string `json:"-"`
	ElementID   string `json:"-"`
	Description string `json:"description"`
	PerformedBy string `json:"-"`
}

type TransferPartInput struct {
	TypeID       string `json:"-"`
	ElementID    string `json:"-"`
	TargetOrgMSP string `json:"targetOrgMsp"`
	Description  string `json:"description"`
	PerformedBy  string `json:"-"`
}

// PartService defines blockchain operations used by HTTP handlers (mocked in unit tests).
type PartService interface {
	RegisterPart(ctx context.Context, in RegisterPartInput) (*AutoPart, error)
	RecordRepair(ctx context.Context, in RecordRepairInput) (*AutoPart, error)
	TransferPart(ctx context.Context, in TransferPartInput) (*AutoPart, error)
	GetPart(ctx context.Context, typeID, elementID string) (*AutoPart, error)
	ListParts(ctx context.Context, typeID string) ([]*AutoPart, error)
	GetPartHistory(ctx context.Context, typeID, elementID string) ([]*HistoryRecord, error)
}

type GatewayConfig struct {
	MSPID         string
	PeerEndpoint  string
	GatewayPeer   string
	CertPath      string
	KeyPath       string
	TLSCertPath   string
	ChannelName   string
	ChaincodeName string
}

type GatewayClient struct {
	conn     *grpc.ClientConn
	gw       *client.Gateway
	contract *client.Contract
}

func NewGatewayClient(cfg GatewayConfig) (*GatewayClient, error) {
	tlsCert, err := loadCertificate(cfg.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("load TLS root cert: %w", err)
	}
	clientCert, err := loadCertificate(cfg.CertPath)
	if err != nil {
		return nil, fmt.Errorf("load client cert: %w", err)
	}
	id, err := identity.NewX509Identity(cfg.MSPID, clientCert)
	if err != nil {
		return nil, fmt.Errorf("create X509 identity: %w", err)
	}
	signer, err := loadPrivateKeySigner(cfg.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("load private key signer: %w", err)
	}

	certPool := x509.NewCertPool()
	certPool.AddCert(tlsCert)
	conn, err := grpc.NewClient(
		cfg.PeerEndpoint,
		grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(certPool, cfg.GatewayPeer)),
	)
	if err != nil {
		return nil, fmt.Errorf("create gRPC client: %w", err)
	}

	gw, err := client.Connect(
		id,
		client.WithSign(signer),
		client.WithHash(hash.SHA256),
		client.WithClientConnection(conn),
		client.WithEvaluateTimeout(10*time.Second),
		client.WithEndorseTimeout(20*time.Second),
		client.WithSubmitTimeout(10*time.Second),
		client.WithCommitStatusTimeout(60*time.Second),
	)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("connect fabric gateway: %w", err)
	}

	return &GatewayClient{
		conn:     conn,
		gw:       gw,
		contract: gw.GetNetwork(cfg.ChannelName).GetContract(cfg.ChaincodeName),
	}, nil
}

func (g *GatewayClient) Close() error {
	if g.gw != nil {
		_ = g.gw.Close()
	}
	if g.conn != nil {
		return g.conn.Close()
	}
	return nil
}

func (g *GatewayClient) RegisterPart(_ context.Context, in RegisterPartInput) (*AutoPart, error) {
	return callPart(g.contract.SubmitTransaction, "RegisterPart",
		in.TypeID,
		in.ElementID,
		strconv.Itoa(in.MileageKm),
		in.FuelType,
		strconv.Itoa(in.GearCount),
		in.TransmissionType,
		in.BrakeType,
		strconv.Itoa(in.PadThicknessMM),
		in.Description,
		in.PerformedBy,
	)
}

func (g *GatewayClient) RecordRepair(_ context.Context, in RecordRepairInput) (*AutoPart, error) {
	return callPart(g.contract.SubmitTransaction, "RecordRepair",
		in.TypeID, in.ElementID, in.Description, in.PerformedBy,
	)
}

func (g *GatewayClient) TransferPart(_ context.Context, in TransferPartInput) (*AutoPart, error) {
	return callPart(g.contract.SubmitTransaction, "TransferPart",
		in.TypeID, in.ElementID, in.TargetOrgMSP, in.Description, in.PerformedBy,
	)
}

func (g *GatewayClient) GetPart(_ context.Context, typeID, elementID string) (*AutoPart, error) {
	return callPart(g.contract.EvaluateTransaction, "GetPart", typeID, elementID)
}

func (g *GatewayClient) ListParts(_ context.Context, typeID string) ([]*AutoPart, error) {
	return callSlice[*AutoPart](g.contract.EvaluateTransaction, "ListParts", typeID)
}

func (g *GatewayClient) GetPartHistory(_ context.Context, typeID, elementID string) ([]*HistoryRecord, error) {
	return callSlice[*HistoryRecord](g.contract.EvaluateTransaction, "GetPartHistory", typeID, elementID)
}

func callPart(fn func(string, ...string) ([]byte, error), name string, args ...string) (*AutoPart, error) {
	raw, err := fn(name, args...)
	if err != nil {
		return nil, unwrapGatewayError(err)
	}
	var part AutoPart
	if err := json.Unmarshal(raw, &part); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", name, err)
	}
	return &part, nil
}

func callSlice[T any](fn func(string, ...string) ([]byte, error), name string, args ...string) ([]T, error) {
	raw, err := fn(name, args...)
	if err != nil {
		return nil, unwrapGatewayError(err)
	}
	if len(raw) == 0 {
		return []T{}, nil
	}
	var items []T
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", name, err)
	}
	if items == nil {
		return []T{}, nil
	}
	return items, nil
}

func readFileOrFirstInDir(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return os.ReadFile(path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			return os.ReadFile(filepath.Join(path, e.Name()))
		}
	}
	return nil, fmt.Errorf("no files found in %s", path)
}

func loadCertificate(path string) (*x509.Certificate, error) {
	pemBytes, err := readFileOrFirstInDir(path)
	if err != nil {
		return nil, err
	}
	return identity.CertificateFromPEM(pemBytes)
}

func loadPrivateKeySigner(path string) (identity.Sign, error) {
	pemBytes, err := readFileOrFirstInDir(path)
	if err != nil {
		return nil, err
	}
	privateKey, err := identity.PrivateKeyFromPEM(pemBytes)
	if err != nil {
		return nil, err
	}
	return identity.NewPrivateKeySign(privateKey)
}

// unwrapGatewayError extracts chaincode error details surfaced by Fabric Gateway gRPC errors.
func unwrapGatewayError(err error) error {
	if err == nil {
		return nil
	}
	s := status.Convert(err)
	parts := []string{s.Message()}
	for _, d := range s.Details() {
		parts = append(parts, fmt.Sprintf("%v", d))
	}
	return errors.New(strings.Join(parts, " | "))
}
