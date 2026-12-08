package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role         string          `json:"role"`
	Content      string          `json:"content,omitempty"`
	ToolCalls    []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID   string          `json:"tool_call_id,omitempty"`
	ExtraContent json.RawMessage `json:"extra_content,omitempty"`
}

type ToolCall struct {
	ID           string          `json:"id"`
	Type         string          `json:"type"`
	Function     FunctionCall    `json:"function"`
	ExtraContent json.RawMessage `json:"extra_content,omitempty"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolDefinition struct {
	Type     string         `json:"type"`
	Function FunctionSchema `json:"function"`
}

type FunctionSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatRequest struct {
	Model           string           `json:"model"`
	Messages        []Message        `json:"messages"`
	Tools           []ToolDefinition `json:"tools,omitempty"`
	ToolChoice      string           `json:"tool_choice,omitempty"`
	ReasoningEffort string           `json:"reasoning_effort,omitempty"`
	Temperature     float64          `json:"temperature"`
	Stream          bool             `json:"stream,omitempty"`
	StreamOptions   *streamOptions   `json:"stream_options,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type deltaToolCall struct {
	Index        *int            `json:"index,omitempty"`
	ID           string          `json:"id,omitempty"`
	Type         string          `json:"type,omitempty"`
	ExtraContent json.RawMessage `json:"extra_content,omitempty"`
	Function     struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Role      string          `json:"role,omitempty"`
			Content   string          `json:"content,omitempty"`
			ToolCalls []deltaToolCall `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage *Usage `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type Client struct {
	baseURL    string
	apiKey     string
	model      string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey, model string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (c *Client) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, Usage, error) {
	return c.CompleteStream(ctx, messages, tools, nil)
}

// CompleteStream streams assistant tokens via onToken while reassembling tool_calls and thought signatures.
func (c *Client) CompleteStream(ctx context.Context, messages []Message, tools []ToolDefinition, onToken func(string)) (Message, Usage, error) {
	reqBody := chatRequest{
		Model:           c.model,
		Messages:        messages,
		ReasoningEffort: "low",
		Temperature:     0.1,
		Stream:          true,
		StreamOptions:   &streamOptions{IncludeUsage: true},
	}
	if len(tools) > 0 {
		reqBody.Tools = tools
		reqBody.ToolChoice = "auto"
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return Message{}, Usage{}, err
	}

	var resp *http.Response
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*800) * time.Millisecond)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
		if err != nil {
			return Message{}, Usage{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "text/event-stream")

		resp, err = c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("provider status %d: %s", resp.StatusCode, string(bodyBytes))
			continue
		}
		if resp.StatusCode != http.StatusOK {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return Message{}, Usage{}, fmt.Errorf("LLM API error (%d): %s", resp.StatusCode, string(bodyBytes))
		}
		break
	}
	if resp == nil {
		return Message{}, Usage{}, fmt.Errorf("LLM stream failed after retries: %w", lastErr)
	}
	defer resp.Body.Close()

	var contentBuf strings.Builder
	var totalUsage Usage
	toolCallsMap := make(map[int]*ToolCall)
	var toolOrder []int

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil {
			return Message{}, Usage{}, fmt.Errorf("LLM stream error: %s", chunk.Error.Message)
		}
		if chunk.Usage != nil {
			totalUsage = *chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta
		if delta.Content != "" {
			contentBuf.WriteString(delta.Content)
			if onToken != nil {
				onToken(delta.Content)
			}
		}

		for _, dtc := range delta.ToolCalls {
			idx := 0
			if dtc.Index != nil {
				idx = *dtc.Index
			} else if len(toolOrder) > 0 {
				lastIdx := toolOrder[len(toolOrder)-1]
				if dtc.ID != "" && toolCallsMap[lastIdx].ID != "" && toolCallsMap[lastIdx].ID != dtc.ID {
					idx = lastIdx + 1
				} else {
					idx = lastIdx
				}
			}

			tc, exists := toolCallsMap[idx]
			if !exists {
				tc = &ToolCall{Type: "function"}
				toolCallsMap[idx] = tc
				toolOrder = append(toolOrder, idx)
			}
			if dtc.ID != "" {
				tc.ID = dtc.ID
			}
			if dtc.Type != "" {
				tc.Type = dtc.Type
			}
			if len(dtc.ExtraContent) > 0 {
				tc.ExtraContent = dtc.ExtraContent
			}
			if dtc.Function.Name != "" {
				tc.Function.Name += dtc.Function.Name
			}
			if dtc.Function.Arguments != "" {
				tc.Function.Arguments += dtc.Function.Arguments
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return Message{}, Usage{}, fmt.Errorf("read SSE stream: %w", err)
	}

	var assembledCalls []ToolCall
	for _, idx := range toolOrder {
		assembledCalls = append(assembledCalls, *toolCallsMap[idx])
	}

	return Message{
		Role:      "assistant",
		Content:   contentBuf.String(),
		ToolCalls: assembledCalls,
	}, totalUsage, nil
}