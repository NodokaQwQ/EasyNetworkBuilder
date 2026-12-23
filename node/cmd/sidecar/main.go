package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	pkg_flags "github.com/NodokaQwQ/EasyNetworkBuilder/node/cmd/flags"
	nodemgtruntime "github.com/NodokaQwQ/EasyNetworkBuilder/node/nodemgt/runtime"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/node/protocol/v2"
)

const maxMessageSize = 8 << 20

type request struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type response struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type bridge struct {
	mu      sync.Mutex
	conn    net.Conn
	pending map[string]string
}

func (b *bridge) emit(method string, params any) {
	raw, err := json.Marshal(params)
	if err != nil {
		log.Printf("sidecar marshal result %s: %v", method, err)
		return
	}
	opID := operationID(params)
	b.mu.Lock()
	defer b.mu.Unlock()
	id := b.pending[opID]
	if id != "" {
		delete(b.pending, opID)
	}
	if b.conn == nil {
		return
	}
	line, err := json.Marshal(response{ID: id, Method: method, Params: raw})
	if err == nil {
		_, err = b.conn.Write(append(line, '\n'))
	}
	if err != nil {
		log.Printf("sidecar write result %s: %v", method, err)
	}
}

func operationID(params any) string {
	raw, _ := json.Marshal(params)
	var value struct {
		OperationID string `json:"operation_id"`
	}
	_ = json.Unmarshal(raw, &value)
	return strings.TrimSpace(value.OperationID)
}

func main() {
	socket := flag.String("socket", "/run/enb/node-sidecar.sock", "Unix socket for the MIT Node")
	config := flag.String("config", "/app/nodemgt/node.json", "Node configuration file used for persistent sidecar state")
	flag.Parse()
	if err := os.MkdirAll(filepath.Dir(*socket), 0700); err != nil {
		log.Fatal(err)
	}
	_ = os.Remove(*socket)
	listener, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(*socket)
	}()
	_ = os.Chmod(*socket, 0600)
	// The MIT Node is the permission authority. A connected helper is only
	// reachable through that gated local socket, so its internal adapters must
	// be enabled to execute the already-authorized request.
	pkg_flags.GlobalConfig.RemoteControlEnabled = true
	pkg_flags.GlobalConfig.RemotePermissions = "firewall,protection,containers"

	bridge := &bridge{pending: map[string]string{}}
	rt, err := nodemgtruntime.Start(*config, bridge.emit)
	if err != nil {
		log.Fatal(fmt.Errorf("start nodemgt runtime: %w", err))
	}
	defer rt.Stop()
	containers := newSidecarContainersHandler()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("sidecar accept: %v", err)
			continue
		}
		go serveConnection(ctx, bridge, rt, containers, conn)
	}
}

func serveConnection(ctx context.Context, bridge *bridge, rt interface {
	HandleControl(any, string) bool
}, containers *sidecarContainersHandler, conn net.Conn) {
	defer conn.Close()
	bridge.mu.Lock()
	bridge.conn = conn
	bridge.mu.Unlock()
	defer func() {
		bridge.mu.Lock()
		if bridge.conn == conn {
			bridge.conn = nil
		}
		bridge.mu.Unlock()
	}()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4096), maxMessageSize)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return
		default:
		}
		var req request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			writeError(conn, "", "invalid sidecar request: "+err.Error())
			continue
		}
		if req.Method == v2.MethodAgentContainers || req.Method == v2.MethodAgentContainersCancel {
			containers.handle(req.Method, req.Params, func(result v2.ContainersResult) {
				if err := bridge.writeResult(conn, req.ID, v2.MethodAgentContainersResult, result); err != nil {
					log.Printf("sidecar write container result: %v", err)
				}
			})
			continue
		}
		if req.Method != v2.MethodNodemgtControl {
			if handleAgentRequest(bridge, conn, req) {
				continue
			}
			writeError(conn, req.ID, "unsupported sidecar method "+req.Method)
			continue
		}
		opID := operationID(req.Params)
		bridge.mu.Lock()
		bridge.pending[opID] = req.ID
		bridge.mu.Unlock()
		if !rt.HandleControl(req.Params, req.ID) {
			bridge.mu.Lock()
			delete(bridge.pending, opID)
			bridge.mu.Unlock()
			writeError(conn, req.ID, "nodemgt control rejected")
		}
	}
}

func writeError(conn net.Conn, id, message string) {
	line, _ := json.Marshal(response{ID: id, Error: message})
	_, _ = conn.Write(append(line, '\n'))
}
