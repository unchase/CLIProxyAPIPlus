package chat_completions

import (
	"encoding/json"

	log "github.com/sirupsen/logrus"
)

// antigravityMaxTokens is the hard limit for Antigravity (Claude on Vertex) context window.
const antigravityMaxTokens = 200_000

// antigravityTargetTokens is the target size we trim to, leaving headroom for output tokens.
const antigravityTargetTokens = 190_000

// estimateTokens estimates the number of tokens in a JSON payload.
// Uses a conservative heuristic: 1 token ≈ 3.5 characters (works well for mixed
// code/text content in English/Russian).
func estimateTokens(data []byte) int {
	return int(float64(len(data)) / 3.5)
}

// openAIMessage is a minimal struct for unmarshalling OpenAI messages.
type openAIMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content,omitempty"`
	// Keep all other fields as-is
	Extra map[string]json.RawMessage `json:"-"`
}

// trimOpenAIMessagesToLimit trims messages[] in an OpenAI-format request body
// so that the estimated token count stays within targetTokens.
//
// Strategy:
//  1. Count tokens in the full body.
//  2. If within limit — return as-is.
//  3. Otherwise, parse messages[], separate system messages from the rest.
//  4. Remove oldest non-system messages one by one until we fit.
//  5. If still over limit (system prompts alone are too big) — log a warning and return best effort.
func trimOpenAIMessagesToLimit(rawJSON []byte) []byte {
	if estimateTokens(rawJSON) <= antigravityTargetTokens {
		return rawJSON
	}

	// Parse the full request
	var req map[string]json.RawMessage
	if err := json.Unmarshal(rawJSON, &req); err != nil {
		log.Warnf("context_trimmer: failed to parse request JSON, skipping trim: %v", err)
		return rawJSON
	}

	messagesRaw, ok := req["messages"]
	if !ok {
		// No messages array — nothing to trim
		return rawJSON
	}

	var messages []json.RawMessage
	if err := json.Unmarshal(messagesRaw, &messages); err != nil {
		log.Warnf("context_trimmer: failed to parse messages array, skipping trim: %v", err)
		return rawJSON
	}

	if len(messages) == 0 {
		return rawJSON
	}

	// Separate system messages (always kept) from trimable messages
	type indexedMsg struct {
		idx int
		raw json.RawMessage
	}

	var systemMsgs []indexedMsg
	var otherMsgs []indexedMsg

	for i, msg := range messages {
		// Quick check for role without full unmarshal
		var roleCheck struct {
			Role string `json:"role"`
		}
		if err := json.Unmarshal(msg, &roleCheck); err == nil && roleCheck.Role == "system" {
			systemMsgs = append(systemMsgs, indexedMsg{idx: i, raw: msg})
		} else {
			otherMsgs = append(otherMsgs, indexedMsg{idx: i, raw: msg})
		}
	}

	// Remove oldest non-system messages until we fit
	removed := 0
	for len(otherMsgs) > 0 && estimateTokens(rawJSON) > antigravityTargetTokens {
		// Remove the oldest (first) non-system message
		otherMsgs = otherMsgs[1:]
		removed++

		// Rebuild messages slice preserving original order: system + remaining others, sorted by original index
		rebuilt := make([]json.RawMessage, 0, len(systemMsgs)+len(otherMsgs))
		// Merge by original index
		si, oi := 0, 0
		for si < len(systemMsgs) || oi < len(otherMsgs) {
			if si >= len(systemMsgs) {
				rebuilt = append(rebuilt, otherMsgs[oi].raw)
				oi++
			} else if oi >= len(otherMsgs) {
				rebuilt = append(rebuilt, systemMsgs[si].raw)
				si++
			} else if systemMsgs[si].idx < otherMsgs[oi].idx {
				rebuilt = append(rebuilt, systemMsgs[si].raw)
				si++
			} else {
				rebuilt = append(rebuilt, otherMsgs[oi].raw)
				oi++
			}
		}

		newMsgsBytes, err := json.Marshal(rebuilt)
		if err != nil {
			log.Warnf("context_trimmer: failed to marshal trimmed messages: %v", err)
			return rawJSON
		}
		req["messages"] = newMsgsBytes

		newBody, err := json.Marshal(req)
		if err != nil {
			log.Warnf("context_trimmer: failed to marshal trimmed request: %v", err)
			return rawJSON
		}
		rawJSON = newBody
	}

	if removed > 0 {
		estimatedFinal := estimateTokens(rawJSON)
		log.Infof("context_trimmer: trimmed %d oldest messages to fit within %d token limit (estimated ~%d tokens remaining)",
			removed, antigravityTargetTokens, estimatedFinal)
	}

	if estimateTokens(rawJSON) > antigravityMaxTokens {
		log.Warnf("context_trimmer: after trimming all non-system messages, estimated tokens (%d) still exceeds limit (%d) — system prompt may be too large",
			estimateTokens(rawJSON), antigravityMaxTokens)
	}

	return rawJSON
}
