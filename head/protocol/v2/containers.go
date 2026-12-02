package v2

import (
	"encoding/json"
	"time"
)

const MethodAgentContainers = "agent.containers"
const MethodAgentContainersResult = "agent.containers.result"
const MethodAgentContainersCancel = "agent.containers.cancel"

type ContainersRequest struct {
	RequestID string          `json:"request_id"`
	Action    string          `json:"action"`
	Deadline  time.Time       `json:"deadline"`
	Payload   json.RawMessage `json:"payload"`
}

type ContainersResult struct {
	RequestID string          `json:"request_id"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     string          `json:"error,omitempty"`
}
