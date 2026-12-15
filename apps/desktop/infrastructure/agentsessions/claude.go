package agentsessions

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
)

type claudeParser struct {
	versions []string
	since    time.Time
	prompt   domain.Evidence
	promptID string
	parent   string
}

type claudeLine struct {
	Type           string
	Version        string
	Session        string `json:"sessionId"`
	ID             string `json:"uuid"`
	Parent         string `json:"parentUuid"`
	Timestamp      time.Time
	Sidechain      bool `json:"isSidechain"`
	Meta           bool `json:"isMeta"`
	Compact        bool `json:"isCompactSummary"`
	TranscriptOnly bool `json:"isVisibleInTranscriptOnly"`
	APIError       bool `json:"isApiErrorMessage"`
	Message        struct {
		Role       string
		Content    json.RawMessage
		StopReason string `json:"stop_reason"`
	}
}

func (p *claudeParser) pending() bool { return p.parent != "" }

func (p *claudeParser) read(data []byte) ([]domain.Evidence, error) {
	var line claudeLine
	if json.Unmarshal(data, &line) != nil || line.Type == "" {
		return nil, ParseFailed
	}
	if line.Version != "" && !slices.Contains(p.versions, line.Version) && !line.Timestamp.Before(p.since) {
		return nil, ParseFailed
	}
	switch line.Type {
	case "system", "attachment", "file-history-snapshot", "queue-operation", "last-prompt", "custom-title":
		return nil, nil
	case "user", "assistant":
	default:
		return nil, ParseFailed
	}
	if line.Timestamp.IsZero() {
		return nil, ParseFailed
	}
	if line.Timestamp.Before(p.since) || line.Sidechain || line.Meta || line.Compact || line.TranscriptOnly {
		return nil, nil
	}
	if line.Version == "" || !slices.Contains(p.versions, line.Version) || line.ID == "" || line.Session == "" || line.Message.Role != line.Type {
		return nil, ParseFailed
	}
	text, hasTool, err := claudeText(line.Message.Content, line.Type)
	if err != nil {
		return nil, err
	}
	if line.Type == "user" && !hasTool && text != "" {
		if p.pending() {
			return nil, ParseFailed
		}
		p.prompt = agentEvidence(application.AgentClaudeCode, line.Session, line.ID, line.Timestamp, domain.AgentRoleUser, text)
		p.promptID = line.ID
		p.parent = line.ID
		return nil, nil
	}
	if !p.pending() {
		return nil, nil
	}
	if line.Parent != p.parent || line.Session != p.prompt.AgentSession {
		return nil, ParseFailed
	}
	p.parent = line.ID
	if line.APIError || line.Message.StopReason == "max_tokens" || line.Message.StopReason == "refusal" {
		p.parent = ""
		return nil, nil
	}
	if line.Type != "assistant" {
		return nil, nil
	}
	switch line.Message.StopReason {
	case "", "tool_use", "pause_turn":
		return nil, nil
	case "end_turn", "stop_sequence":
		if text == "" || hasTool {
			return nil, ParseFailed
		}
		p.parent = ""
		reply := agentEvidence(application.AgentClaudeCode, line.Session, p.promptID, line.Timestamp, domain.AgentRoleAssistant, text)
		return []domain.Evidence{p.prompt, reply}, nil
	default:
		return nil, ParseFailed
	}
}

func claudeText(raw json.RawMessage, role string) (string, bool, error) {
	var text string
	if role == "user" && len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text), false, nil
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(raw, &blocks) != nil || blocks == nil {
		return "", false, ParseFailed
	}
	var texts []string
	var tool bool
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if value := strings.TrimSpace(block.Text); value != "" {
				texts = append(texts, value)
			}
		case "tool_result", "tool_use", "server_tool_use", "web_search_tool_result":
			tool = true
		case "thinking", "redacted_thinking", "image", "document":
		default:
			return "", false, ParseFailed
		}
	}
	return strings.Join(texts, "\n"), tool, nil
}

func agentEvidence(client application.AgentClient, session, turn string, timestamp time.Time, role domain.AgentRole, text string) domain.Evidence {
	return domain.Evidence{
		SourceKind: domain.EvidenceAgents, AgentClient: string(client), AgentSession: session,
		AgentTurn: turn + ":" + string(role), AgentRole: role, CapturedAt: timestamp.UTC(), Text: text,
	}
}
