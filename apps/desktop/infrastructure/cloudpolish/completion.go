package cloudpolish

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"arion.local/core/domain"
	"arion.local/desktop/infrastructure/llm/engine"
	"arion.local/desktop/infrastructure/llm/prompt"
	"github.com/AstraFoundry/republic"
)

// Complete reuses the connected provider transport for explicitly authorized
// chat tasks. It does not authorize ranking or send anything on its own.
// The production UI does not wire this method to keyboard context.
func (s *Service) Complete(ctx context.Context, req prompt.ChatRequest) (engine.Result, error) {
	chat, err := s.completionModel(ctx)
	if err != nil {
		return engine.Result{}, err
	}
	return s.completeChat(ctx, chat, req)
}

// Bind the provider and model once for all stages of a rewrite.
func (s *Service) completionModel(ctx context.Context) (*republic.ChatModel, error) {
	s.mu.Lock()
	model := s.model
	format := s.completionFormat
	s.mu.Unlock()
	if model == "" {
		return nil, domain.WithDiagnostic(domain.CodeModelMissing, domain.PhaseSetup, domain.ReasonCloudModelMissing, domain.Fail(domain.CodeModelMissing, "no completion model chosen"))
	}
	p, err := s.ready(ctx)
	if err != nil {
		return nil, domain.WithPhase(domain.PhaseSetup, s.settle(err, CodeNetwork))
	}
	chat, err := p.GetModel(model)
	if err != nil {
		return nil, domain.WithPhase(domain.PhaseSetup, failReason(CodeModels, domain.ReasonCloudModelLookup, err))
	}
	if format != "" {
		chat.Format = republic.WireFormat{Format: format, Dialect: p.Name}
	}
	return chat, nil
}

func (s *Service) completeChat(ctx context.Context, chat *republic.ChatModel, req prompt.ChatRequest) (engine.Result, error) {
	if err := ctx.Err(); err != nil {
		return engine.Result{}, err
	}
	messages := make([]republic.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			messages = append(messages, republic.System(m.Content))
		case "user":
			messages = append(messages, republic.User(republic.Text(m.Content)))
		case "assistant":
			messages = append(messages, republic.Assistant(republic.Text(m.Content)))
		default:
			return engine.Result{}, domain.WithDiagnostic(domain.CodeModelUnsupported, "", domain.ReasonCloudRoleUnsupported, errors.New("unsupported completion role"))
		}
	}
	options := republic.Options{}
	// The Codex backend rejects token caps; its request is bounded by the
	// coordinator's deadline instead. Other wire formats translate this cap.
	if chat.Provider.Name != "codex" {
		options["max_tokens"] = req.MaxTokens
	}
	// Selection is validated by the shared bounded-choice protocol. Cloud
	// models receive its JSON instruction in the prompt; native grammar fields
	// are specific to llama.cpp and are never copied into provider requests.
	response, err := s.chatWithoutThinking(ctx, chat, messages, options, req.AllowThinking)
	if err = s.settle(classifyCompletion(err), CodeNetwork); err != nil {
		return engine.Result{}, err
	}
	if !utf8.ValidString(response.Text()) {
		return engine.Result{}, domain.WithDiagnostic(domain.CodeRewriteRejected, "", domain.ReasonCloudInvalidUTF8, errors.New("completion is not UTF-8"))
	}
	return engine.Result{Text: response.Text(), Truncated: response.FinishReason != "stop" || response.Refusal != ""}, nil
}

// reasoningEfforts are tried in order when thinking is off: Republic
// translates none into each provider's off switch, and a model that cannot
// disable reasoning refuses it, so the request falls back to the least
// reasoning the model accepts.
var reasoningEfforts = []string{"none", "minimal", "low"}

// chatWithoutThinking sends the request with thinking off. A model that
// refuses "none" because its reasoning is mandatory is retried with the next
// effort only when the user allowed it (SetReasoningFallback); otherwise the
// refusal is returned. The effort a model accepted is reused for later
// requests.
func (s *Service) chatWithoutThinking(ctx context.Context, chat *republic.ChatModel, messages []republic.Message, options republic.Options, allowThinking bool) (republic.Response, error) {
	if allowThinking {
		return chat.Chat(ctx, messages, options)
	}
	key := chat.Provider.Name + "/" + chat.Name
	s.mu.Lock()
	floor := s.reasoningFloor[key]
	fallback := s.reasoningFallback
	s.mu.Unlock()
	// A remembered effort applies only while the user allows reasoning;
	// turning the switch off returns every request to "none".
	start := 0
	for i, effort := range reasoningEfforts {
		if fallback && effort == floor {
			start = i
		}
	}
	var (
		response republic.Response
		err      error
	)
	for i := start; i < len(reasoningEfforts); i++ {
		options["reasoning_effort"] = reasoningEfforts[i]
		response, err = chat.Chat(ctx, messages, options)
		if err == nil && i > 0 {
			s.mu.Lock()
			if s.reasoningFloor == nil {
				s.reasoningFloor = map[string]string{}
			}
			s.reasoningFloor[key] = reasoningEfforts[i]
			s.mu.Unlock()
		}
		if err == nil || !fallback || !reasoningMandatory(err) {
			break
		}
	}
	return response, err
}

// reasoningMandatory reports the provider's refusal to turn reasoning off,
// which OpenRouter returns as HTTP 400 before routing the request.
func reasoningMandatory(err error) bool {
	var failure *republic.Error
	if !errors.As(err, &failure) || failure.StatusCode != 400 {
		return false
	}
	return strings.Contains(strings.ToLower(failure.Message+failure.Body), "cannot be disabled")
}

// NewAPICompletion is an explicit evaluation entry point for API-key or local
// compatible endpoints. It never reads stored credentials or signs in.
func NewAPICompletion(provider, key, model, base, format string) (*Service, error) {
	if provider == ChatGPT || provider == DeepSeekAccount || !Known(provider) || key == "" || model == "" {
		return nil, errors.New("explicit API provider, key and model required")
	}
	if NeedsBase(provider) {
		normalized, err := normalizeBaseURL(base)
		if err != nil {
			return nil, errors.New("explicit API provider, key, model and base URL required")
		}
		base = normalized
	}
	if format != "" && format != "chat" && format != "responses" {
		return nil, errors.New("unsupported completion wire format")
	}
	s := New(nil, nil, nil, "")
	s.credential = Credential{Provider: provider, APIKey: key}
	if NeedsBase(provider) {
		s.credential.BaseURL = base
	}
	s.model = model
	s.base = base
	s.completionFormat = format
	return s, nil
}

// CloseCompletion releases an evaluation provider without changing credentials.
func (s *Service) CloseCompletion() { s.mu.Lock(); defer s.mu.Unlock(); s.closeLocked() }
