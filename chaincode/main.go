package main

import (
	"log"
	"os"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"gklb_intm126/chaincode/contract"
)

func main() {
	cc, err := contractapi.NewChaincode(&contract.SmartContract{})
	if err != nil {
		log.Panicf("error creating autoparts chaincode: %v", err)
	}

	addr := os.Getenv("CHAINCODE_SERVER_ADDRESS")
	if addr == "" {
		addr = "0.0.0.0:9999"
	}

	server := &shim.ChaincodeServer{
		CCID:     os.Getenv("CHAINCODE_ID"),
		Address:  addr,
		CC:       cc,
		TLSProps: shim.TLSProperties{Disabled: true},
	}
	if err := server.Start(); err != nil {
		log.Panicf("error starting autoparts chaincode server: %v", err)
	}
}
