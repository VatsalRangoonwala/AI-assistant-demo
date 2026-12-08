package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"AI-assistant-demo/internal/ai"
	"AI-assistant-demo/internal/domain"
	"AI-assistant-demo/internal/service"
)

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	if scanner.Err() != nil {
		return
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			os.Setenv(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
}

func main() {
	loadEnvFile(".env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")

	if apiKey == "" || apiKey == "your_free_api_key_here" {
		log.Fatal("Set LLM_API_KEY in .env before starting the server")
	}

	store := service.NewSeededStore()
	llmClient := ai.NewClient(baseURL, apiKey, model)
	agent := ai.NewAgent(llmClient, store)

	mux := http.NewServeMux()

	// Serve UI
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "web/index.html")
	})

	// Return tenant data + audit logs for the live inspector
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		bizID := r.URL.Query().Get("business_id")
		if bizID == "" {
			bizID = "biz_acme"
		}
		writeJSON(w, http.StatusOK, store.Snapshot(bizID))
	})

	// Chat endpoint
	mux.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BusinessID string       `json:"business_id"`
			Role       domain.Role  `json:"role"`
			Message    string       `json:"message"`
			History    []ai.Message `json:"history"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if req.BusinessID == "" {
			req.BusinessID = "biz_acme"
		}
		if req.Role == "" {
			req.Role = domain.RoleOwner
		}

		userCtx := domain.UserContext{
			BusinessID: req.BusinessID,
			UserID:     "usr_demo_01",
			UserName:   "Aarav Mehta",
			Role:       req.Role,
		}

		resp, err := agent.Run(r.Context(), userCtx, req.History, req.Message)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Streaming SSE chat endpoint
	mux.HandleFunc("POST /api/chat/stream", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BusinessID string       `json:"business_id"`
			Role       domain.Role  `json:"role"`
			Message    string       `json:"message"`
			History    []ai.Message `json:"history"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if req.BusinessID == "" {
			req.BusinessID = "biz_acme"
		}
		if req.Role == "" {
			req.Role = domain.RoleOwner
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")

		rc := http.NewResponseController(w)
		sendSSE := func(ev ai.StreamEvent) {
			b, err := json.Marshal(ev)
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(b))
			_ = rc.Flush()
		}

		userCtx := domain.UserContext{
			BusinessID: req.BusinessID,
			UserID:     "usr_demo_01",
			UserName:   "Aarav Mehta",
			Role:       req.Role,
		}

		if err := agent.RunStream(r.Context(), userCtx, req.History, req.Message, sendSSE); err != nil {
			sendSSE(ai.StreamEvent{Type: "error", Content: err.Error()})
		}
	})

	// Confirmation approval / rejection endpoint
	mux.HandleFunc("POST /api/confirm", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ActionID   string      `json:"action_id"`
			BusinessID string      `json:"business_id"`
			Role       domain.Role `json:"role"`
			Approved   bool        `json:"approved"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}

		action, ok := store.PopPendingAction(req.ActionID, req.BusinessID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "action expired or not found"})
			return
		}

		userCtx := domain.UserContext{
			BusinessID: req.BusinessID,
			UserID:     "usr_demo_01",
			UserName:   "Aarav Mehta",
			Role:       req.Role,
		}

		if !req.Approved {
			store.AddAudit(domain.AuditLog{
				Timestamp: time.Now(), BusinessID: req.BusinessID, UserID: userCtx.UserID, Role: req.Role,
				ToolName: action.ToolName, Args: action.ArgsJSON, Status: "REJECTED", Detail: "User cancelled action",
			})
			writeJSON(w, http.StatusOK, map[string]string{"message": "Action cancelled. No database changes were made."})
			return
		}

		msg, err := ai.ExecuteConfirmedAction(store, userCtx, action)
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
	})

	log.Printf("AI Business Assistant Demo running at http://localhost:%s (Model: %s)", port, model)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
