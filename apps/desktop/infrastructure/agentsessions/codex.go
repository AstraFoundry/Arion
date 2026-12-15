package agentsessions

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
)

type codexParser struct {
	versions []string
	since    time.Time
	session  string
	turn     string
	prompt   domain.Evidence
	reply    domain.Evidence
}

type codexLine struct {
	Type      string
	Timestamp time.Time
	Payload   struct {
		Type        string
		ID          string
		Version     string `json:"cli_version"`
		Turn        string `json:"turn_id"`
		Role        domain.AgentRole
		Phase       string
		LastMessage string `json:"last_agent_message"`
		Error       json.RawMessage
		Content     []struct{ Type, Text string }
	}
}

func (p *codexParser) header(data []byte) bool {
	var line codexLine
	if json.Unmarshal(data, &line) != nil || line.Type != "session_meta" || line.Payload.ID == "" ||
		line.Payload.Version == "" || !slices.Contains(p.versions, line.Payload.Version) {
		return false
	}
	p.session = line.Payload.ID
	return true
}

func (p *codexParser) pending() bool { return p.turn != "" }

func (p *codexParser) read(data []byte) ([]domain.Evidence, error) {
	var line codexLine
	if json.Unmarshal(data, &line) != nil || line.Type == "" || line.Timestamp.IsZero() {
		return nil, ParseFailed
	}
	if line.Timestamp.Before(p.since) {
		return nil, nil
	}
	switch line.Type {
	case "turn_context":
		return nil, nil
	case "compacted":
		p.reset()
		return nil, nil
	case "event_msg":
		return p.event(line)
	case "response_item":
		return nil, p.item(line)
	default:
		return nil, ParseFailed
	}
}

func (p *codexParser) reset() {
	p.turn = ""
	p.prompt = domain.Evidence{}
	p.reply = domain.Evidence{}
}

func (p *codexParser) event(line codexLine) ([]domain.Evidence, error) {
	event := line.Payload
	switch event.Type {
	case "task_started":
		if event.Turn == "" || p.pending() {
			return nil, ParseFailed
		}
		p.turn = event.Turn
		return nil, nil
	case "task_complete", "turn_aborted":
		if !p.pending() {
			return nil, nil
		}
		if event.Turn != p.turn {
			return nil, ParseFailed
		}
		defer p.reset()
		if event.Type == "turn_aborted" || (len(event.Error) != 0 && !bytes.Equal(event.Error, []byte("null"))) {
			return nil, nil
		}
		if p.prompt.Text == "" {
			return nil, nil
		}
		last := strings.TrimSpace(event.LastMessage)
		if p.reply.Text == "" && last != "" {
			p.reply = agentEvidence(application.AgentCodex, p.session, p.turn, line.Timestamp, domain.AgentRoleAssistant, last)
		}
		if p.reply.Text == "" || (last != "" && last != p.reply.Text) {
			return nil, ParseFailed
		}
		return []domain.Evidence{p.prompt, p.reply}, nil
	case "user_message", "agent_message", "agent_reasoning", "token_count", "item_started", "item_completed",
		"exec_command_begin", "exec_command_end", "mcp_tool_call_begin", "mcp_tool_call_end", "web_search_begin",
		"web_search_end", "patch_apply_begin", "patch_apply_end", "context_compacted", "warning":
		return nil, nil
	default:
		return nil, ParseFailed
	}
}

func (p *codexParser) item(line codexLine) error {
	item := line.Payload
	switch item.Type {
	case "reasoning", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output",
		"local_shell_call", "web_search_call", "image_generation_call", "compaction":
		return nil
	case "message":
	default:
		return ParseFailed
	}
	switch item.Role {
	case "developer", "system":
		return nil
	case domain.AgentRoleAssistant:
		switch item.Phase {
		case "commentary", "partial_answer":
			return nil
		case "final_answer":
		default:
			return ParseFailed
		}
	case domain.AgentRoleUser:
	default:
		return ParseFailed
	}
	if !p.pending() {
		return nil
	}
	if item.Content == nil {
		return ParseFailed
	}
	var parts []string
	for _, block := range item.Content {
		switch {
		case block.Type == "input_image" && item.Role == domain.AgentRoleUser:
		case block.Type == "input_text" && item.Role == domain.AgentRoleUser,
			block.Type == "output_text" && item.Role == domain.AgentRoleAssistant:
			if text := strings.TrimSpace(block.Text); text != "" {
				parts = append(parts, text)
			}
		default:
			return ParseFailed
		}
	}
	if len(parts) == 0 {
		return nil
	}
	record := agentEvidence(application.AgentCodex, p.session, p.turn, line.Timestamp, item.Role, strings.Join(parts, "\n"))
	if item.Role == domain.AgentRoleUser {
		if p.prompt.Text != "" || p.reply.Text != "" {
			return ParseFailed
		}
		p.prompt = record
	} else {
		if p.reply.Text != "" {
			return ParseFailed
		}
		p.reply = record
	}
	return nil
}
