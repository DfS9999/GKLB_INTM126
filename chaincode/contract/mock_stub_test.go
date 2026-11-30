package contract_test

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeHistoryEntry struct {
	txID      string
	timestamp time.Time
	value     []byte
	isDelete  bool
}

type fakeStub struct {
	shim.ChaincodeStubInterface
	state   map[string][]byte
	history map[string][]fakeHistoryEntry
	txSeq   int
	now     time.Time
	fn      string
	args    []string
}

func (f *fakeStub) GetFunctionAndParameters() (string, []string) {
	return f.fn, f.args
}

func (f *fakeStub) GetCreator() ([]byte, error) {
	return nil, fmt.Errorf("mock creator")
}

func newFakeStub() *fakeStub {
	return &fakeStub{
		state:   make(map[string][]byte),
		history: make(map[string][]fakeHistoryEntry),
		now:     time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC),
	}
}

func (f *fakeStub) nextTx() {
	f.txSeq++
	f.now = f.now.Add(5 * time.Minute)
}

func (f *fakeStub) GetTxID() string {
	return fmt.Sprintf("tx-%04d", f.txSeq)
}

func (f *fakeStub) GetTxTimestamp() (*timestamppb.Timestamp, error) {
	return timestamppb.New(f.now), nil
}

func (f *fakeStub) CreateCompositeKey(objectType string, attributes []string) (string, error) {
	if objectType == "" {
		return "", fmt.Errorf("objectType must not be empty")
	}
	parts := append([]string{objectType}, attributes...)
	return "\x00" + strings.Join(parts, "\x00") + "\x00", nil
}

func (f *fakeStub) GetState(key string) ([]byte, error) {
	val, ok := f.state[key]
	if !ok {
		return nil, nil
	}
	out := make([]byte, len(val))
	copy(out, val)
	return out, nil
}

func (f *fakeStub) PutState(key string, value []byte) error {
	cp := make([]byte, len(value))
	copy(cp, value)
	f.state[key] = cp
	f.history[key] = append(f.history[key], fakeHistoryEntry{
		txID:      f.GetTxID(),
		timestamp: f.now,
		value:     cp,
	})
	return nil
}

func (f *fakeStub) GetStateByPartialCompositeKey(objectType string, keys []string) (shim.StateQueryIteratorInterface, error) {
	prefix, err := f.CreateCompositeKey(objectType, keys)
	if err != nil {
		return nil, err
	}
	var matchingKeys []string
	for k := range f.state {
		if strings.HasPrefix(k, prefix) {
			matchingKeys = append(matchingKeys, k)
		}
	}
	sort.Strings(matchingKeys)
	items := make([]*queryresult.KV, 0, len(matchingKeys))
	for _, k := range matchingKeys {
		items = append(items, &queryresult.KV{Key: k, Value: f.state[k]})
	}
	return &fakeIterator[*queryresult.KV]{items: items}, nil
}

func (f *fakeStub) GetHistoryForKey(key string) (shim.HistoryQueryIteratorInterface, error) {
	entries := f.history[key]
	mods := make([]*queryresult.KeyModification, 0, len(entries))
	for _, e := range entries {
		mods = append(mods, &queryresult.KeyModification{
			TxId:      e.txID,
			Value:     e.value,
			Timestamp: timestamppb.New(e.timestamp),
			IsDelete:  e.isDelete,
		})
	}
	return &fakeIterator[*queryresult.KeyModification]{items: mods}, nil
}

type fakeIterator[T any] struct {
	items []T
	idx   int
}

func (it *fakeIterator[T]) HasNext() bool { return it.idx < len(it.items) }
func (it *fakeIterator[T]) Next() (T, error) {
	v := it.items[it.idx]
	it.idx++
	return v, nil
}
func (it *fakeIterator[T]) Close() error { return nil }

type fakeClientIdentity struct {
	cid.ClientIdentity
	mspID string
}

func (c *fakeClientIdentity) GetMSPID() (string, error) {
	return c.mspID, nil
}

type fakeTxContext struct {
	contractapi.TransactionContextInterface
	stub *fakeStub
	id   *fakeClientIdentity
}

func newFakeContext(mspID string) *fakeTxContext {
	stub := newFakeStub()
	stub.nextTx()
	return &fakeTxContext{
		stub: stub,
		id:   &fakeClientIdentity{mspID: mspID},
	}
}

func (c *fakeTxContext) setOrg(mspID string) {
	c.id.mspID = mspID
	c.stub.nextTx()
}

func (c *fakeTxContext) nextTx() {
	c.stub.nextTx()
}

func (c *fakeTxContext) GetStub() shim.ChaincodeStubInterface { return c.stub }
func (c *fakeTxContext) GetClientIdentity() cid.ClientIdentity { return c.id }
