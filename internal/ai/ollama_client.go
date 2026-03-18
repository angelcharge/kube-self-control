package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Action defines an executable Kubernetes action proposed by the AI.
type Action struct {
	// e.g., "DeletePod", "PatchDeployment"
	ActionType string `json:"action_type"`
	// e.g., "default"
	Namespace string `json:"namespace"`
	// e.g., "my-crashing-pod"
	ResourceName string `json:"resource_name"`
	// Provide the raw JSON patch or relevant arguments here
	Payload interface{} `json:"payload,omitempty"`
	// Explanation for the action
	Reasoning string `json:"reasoning,omitempty"`
}

// OllamaResponse is the JSON structure expected back from the Ollama chat completions endpoint.
type OllamaResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
}

// Client interfaces with the local in-cluster Ollama API.
type Client struct {
	endpoint string
	model    string
	http     *http.Client
}

// NewClient constructs a new Ollama client.
func NewClient(endpoint, model string) *Client {
	return &Client{
		endpoint: endpoint,
		model:    model,
		http: &http.Client{
			Timeout: 300 * time.Second, // Allow more time for slow model generation in CPU/tunnel environments
		},
	}
}

// DiagnoseAndAct sends the cluster state/logs to the AI and requests a JSON Action response.
func (c *Client) DiagnoseAndAct(ctx context.Context, clusterState string, logs string) (*Action, error) {
	prompt := fmt.Sprintf(`You are an autonomous Kubernetes Administrator interacting with a cluster.
I will provide you with the current state of a failing resource and its logs.
Your job is to diagnose the issue and determine the exact Kubernetes action needed to resolve it.

=== CLUSTER STATE ===
%s

=== LOGS ===
%s

===================================
Respond ONLY with a raw JSON object (no markdown, no backticks, no extra text) Matching this schema:
{
  "action_type": "<DeletePod|RestartDeployment|ScaleDeployment>",
  "namespace": "<target-namespace>",
  "resource_name": "<target-resource-name (EXACTLY AS SHOWN, e.g. 'crashing-app' NOT 'pod crashing-app')>",
  "payload": "<any necessary context or arguments>",
  "reasoning": "<brief explanation of why this action fixes the issue>"
}

`, clusterState, logs)

	// Build the request body for Ollama
	// Ollama chat API: /api/chat
	reqBody := map[string]interface{}{
		"model":  c.model,
		"stream": false,
		"format": "json", // Force JSON output mode in Ollama
		"messages": []map[string]string{
			{
				"role":    "user",
				"content": prompt,
			},
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Make the HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/api/chat", c.endpoint), bytes.NewBuffer(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request to Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Parse the response
	var response OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode Ollama response: %w", err)
	}

	// The `content` string inside the message should be the JSON string representing our `Action`
	var action Action
	if err := json.Unmarshal([]byte(response.Message.Content), &action); err != nil {
		return nil, fmt.Errorf("failed to unmarshal AI content into Action struct. Content was: %s, Error: %w", response.Message.Content, err)
	}

	return &action, nil
}
