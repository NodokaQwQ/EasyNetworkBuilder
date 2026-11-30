package client

import (
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/database/clients"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/protocol/v2"
)

func getClientRuntimeConfig(uuid string) (*v2.ConfigParams, error) {
	return clients.RuntimeConfigForAgent(uuid)
}
