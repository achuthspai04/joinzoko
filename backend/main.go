package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/joho/godotenv"
)

var (
	httpClient = &http.Client{Timeout: 10 * time.Second}
	apiKey     string
)

// ---------------------------------------------------------------------------
// Webhook registration
// ---------------------------------------------------------------------------

func registerWebhook(apiKey, webhookURL string) error {
	body, _ := json.Marshal(map[string]any{
		"url":    webhookURL,
		"events": []string{"message:user:in", "message:store:out"},
	})
	req, _ := http.NewRequest(http.MethodPost, "https://chat.zoko.io/v2/webhook", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", apiKey)

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, b)
	}
	log.Printf("webhook registered: %s", webhookURL)
	return nil
}

// ---------------------------------------------------------------------------
// In-memory event store + stats
// ---------------------------------------------------------------------------

type internalEvent struct {
	customerID string
	agentID    string // agentEmail for human agents (appType "webapp"), appName for bots (appType "enigma"); empty = not an agent
	appType    string
	direction  string // "user:in" | "store:out"
	ts         time.Time
}

var (
	mu      sync.RWMutex
	events  []internalEvent
	seenIDs = make(map[string]struct{})
)

type Stats struct {
	UniqueMembers       int      `json:"uniqueMembers"`
	UniqueAgents        int      `json:"uniqueAgents"`
	AgentNames          []string `json:"agentNames"`
	FirstReplyUnder1Min int      `json:"firstReplyUnder1Min"`
	FirstReplyOver1Min  int      `json:"firstReplyOver1Min"`
}

func todayStart() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

func computeStats() Stats {
	mu.RLock()
	snapshot := make([]internalEvent, len(events))
	copy(snapshot, events)
	mu.RUnlock()

	cutoff := todayStart()
	members := make(map[string]struct{})
	agents := make(map[string]struct{})
	firstIn := make(map[string]time.Time)
	firstOut := make(map[string]time.Time)

	for _, e := range snapshot {
		if e.ts.Before(cutoff) {
			continue
		}
		switch e.direction {
		case "user:in":
			members[e.customerID] = struct{}{}
			if _, seen := firstIn[e.customerID]; !seen {
				firstIn[e.customerID] = e.ts
			}
		case "store:out":
			if e.agentID != "" {
				agents[e.agentID] = struct{}{}
			}
			// Only track first reply if the customer has already messaged first (clock starts at firstIn)
			if e.appType != "broadcast" {
				if _, hasIn := firstIn[e.customerID]; hasIn {
					if _, seen := firstOut[e.customerID]; !seen {
						firstOut[e.customerID] = e.ts
					}
				}
			}
		}
	}

	under, over := 0, 0
	for id, inAt := range firstIn {
		if outAt, replied := firstOut[id]; replied && outAt.After(inAt) {
			if outAt.Sub(inAt) < time.Minute {
				under++
			} else {
				over++
			}
		}
	}

	names := make([]string, 0, len(agents))
	for name := range agents {
		names = append(names, name)
	}

	return Stats{
		UniqueMembers:       len(members),
		UniqueAgents:        len(agents),
		AgentNames:          names,
		FirstReplyUnder1Min: under,
		FirstReplyOver1Min:  over,
	}
}

// ---------------------------------------------------------------------------
// HTTP helpers
// ---------------------------------------------------------------------------

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// POST /send
func sendHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Recipient string `json:"recipient"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Recipient == "" {
		respond(w, http.StatusBadRequest, map[string]any{"success": false, "message": "recipient is required"})
		return
	}

	body, _ := json.Marshal(map[string]any{
		"channel":      "whatsapp",
		"recipient":    req.Recipient,
		"type":         "template",
		"templateId":   "welcome_message_simple",
		"templateArgs": []string{},
	})

	zokoReq, err := http.NewRequest(http.MethodPost, "https://chat.zoko.io/v2/message", bytes.NewBuffer(body))
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"success": false, "message": "failed to build request"})
		return
	}
	zokoReq.Header.Set("Content-Type", "application/json")
	zokoReq.Header.Set("apikey", apiKey)

	resp, err := httpClient.Do(zokoReq)
	if err != nil {
		respond(w, http.StatusBadGateway, map[string]any{"success": false, "message": "failed to reach Zoko"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		respond(w, http.StatusOK, map[string]any{"success": true, "message": "sent"})
		return
	}

	respBody, _ := io.ReadAll(resp.Body)
	var zokoErr struct{ Message string `json:"message"` }
	errMsg := string(respBody)
	if json.Unmarshal(respBody, &zokoErr) == nil && zokoErr.Message != "" {
		errMsg = zokoErr.Message
	}
	respond(w, http.StatusBadGateway, map[string]any{"success": false, "message": errMsg})
}

// POST /webhook — called by Zoko via ngrok
func webhookHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// Read body synchronously (tied to request lifetime), then respond 200 immediately.
	body, _ := io.ReadAll(r.Body)
	w.WriteHeader(http.StatusOK)

	go func() {
		log.Printf("webhook: %s", body)

		var payload struct {
			ID        string `json:"id"`
			Event     string `json:"event"`
			Direction string `json:"direction"` // "FROM_CUSTOMER" | "FROM_STORE"
			AppType   string `json:"appType"`   // "webapp" = human agent, "enigma" = AI bot, "broadcast" = skip
			AppName   string `json:"appName"`   // bot name (enigma only)
			AgentEmail string `json:"agentEmail"` // human agent email (webapp only)
			Customer  struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"customer"`
			PlatformTimestamp string `json:"platformTimestamp"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return
		}

		switch payload.Event {
		case "message:user:in", "message:store:out":
			// handled below
		default:
			return
		}

		// Deduplicate by event ID
		if payload.ID != "" {
			mu.Lock()
			if _, seen := seenIDs[payload.ID]; seen {
				mu.Unlock()
				log.Printf("webhook: duplicate event %s — skipping", payload.ID)
				return
			}
			seenIDs[payload.ID] = struct{}{}
			mu.Unlock()
		}

		ts, err := time.Parse(time.RFC3339, payload.PlatformTimestamp)
		if err != nil {
			log.Printf("webhook: skipping event — invalid timestamp %q: %v", payload.PlatformTimestamp, err)
			return
		}

		// Resolve agent identity for FROM_STORE messages:
		//   webapp + agentEmail  → human agent, identified by email
		//   enigma + appName     → AI bot, identified by bot name
		//   anything else        → not a real agent (template send, broadcast, etc.)
		var agentID string
		if payload.Direction == "FROM_STORE" {
			switch payload.AppType {
			case "webapp":
				agentID = payload.AgentEmail
			case "enigma":
				agentID = payload.AppName
			}
		}

		direction := "user:in"
		if payload.Event == "message:store:out" {
			direction = "store:out"
		}

		mu.Lock()
		events = append(events, internalEvent{
			customerID: payload.Customer.ID,
			agentID:    agentID,
			appType:    payload.AppType,
			direction:  direction,
			ts:         ts,
		})
		mu.Unlock()
	}()
}

// GET /stats
func statsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	respond(w, http.StatusOK, computeStats())
}

// ---------------------------------------------------------------------------
// Entry point
// ---------------------------------------------------------------------------

// ngrokPublicURL asks the local ngrok agent for the active tunnel URL.
// Falls back to WEBHOOK_URL env var if ngrok isn't running.
func ngrokPublicURL() string {
	resp, err := httpClient.Get("http://localhost:4040/api/tunnels")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	var result struct {
		Tunnels []struct {
			PublicURL string `json:"public_url"`
			Proto     string `json:"proto"`
		} `json:"tunnels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ""
	}
	for _, t := range result.Tunnels {
		if t.Proto == "https" {
			return t.PublicURL + "/webhook"
		}
	}
	return ""
}

func main() {
	_ = godotenv.Load()

	apiKey = os.Getenv("ZOKO_API_KEY")
	if apiKey == "" {
		log.Fatal("ZOKO_API_KEY is required")
	}

	// Prefer live ngrok URL; fall back to WEBHOOK_URL in .env
	webhookURL := ngrokPublicURL()
	if webhookURL == "" {
		webhookURL = os.Getenv("WEBHOOK_URL")
	}

	if webhookURL != "" {
		if err := registerWebhook(apiKey, webhookURL); err != nil {
			log.Printf("warning: webhook registration failed: %v", err)
		}
	} else {
		log.Println("warning: no webhook URL found — start ngrok or set WEBHOOK_URL in .env")
	}

	http.HandleFunc("/send", corsMiddleware(sendHandler))
	http.HandleFunc("/stats", corsMiddleware(statsHandler))
	http.HandleFunc("/webhook", webhookHandler)

	log.Println("Backend running on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
