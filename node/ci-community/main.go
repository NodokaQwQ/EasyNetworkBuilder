package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/NodokaQwQ/EasyNetworkBuilder/node/containers"
	"os"
)

func main() {
	b, err := os.ReadFile("/apps.json")
	if err != nil {
		panic(err)
	}
	var apps []json.RawMessage
	if err = json.Unmarshal(b, &apps); err != nil {
		panic(err)
	}
	m := containers.New()
	m.SelfToken = os.Getenv("AGENT_TOKEN")
	for _, app := range apps {
		out, err := m.Execute(context.Background(), "community-deploy", app)
		if err != nil {
			panic(err)
		}
		var result struct{ Failed bool }
		if json.Unmarshal(out, &result) != nil || result.Failed {
			panic("deployment failed")
		}
		if _, err = m.Execute(context.Background(), "community-deploy", app); err == nil {
			panic("duplicate accepted")
		}
		fmt.Println("Deployment succeeded; duplicate rejected")
	}
}
