package bootstrap

import (
	"context"
	"time"

	"arion.local/core/application"
	"arion.local/core/contracts"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/cloudpolish"
	"arion.local/desktop/infrastructure/diagnostics"
	arion "arion.local/desktop/ui/shared/runtime"
)

// cloudRewriteTimeout bounds the cloud's final rewrite: a round trip to a
// provider takes longer than the local worker.
const cloudRewriteTimeout = 15 * time.Second

func (a *App) recordCloudModelFailure(code cloudpolish.Code, status int) {
	a.recordEntry(diagnostics.Entry{Event: "cloud_models_failed", CloudModels: &diagnostics.CloudModelsDiagnostic{
		Failure: string(code), HTTPStatus: status,
	}})
}

// polishRouter is the coordinator's rewriter: the local worker or the
// connected cloud model, as the user chose (ADR 022). The choice is read
// per request, so a change applies to the next dictation.
type polishRouter struct{ a *App }

func (r polishRouter) engine() ports.Rewriter {
	if r.a.preferences().PolishEngine == application.PolishCloud {
		return r.a.cloud
	}
	return r.a.rewriter
}

func (r polishRouter) Rewrite(ctx context.Context, req ports.RewriteRequest) (ports.RewriteResult, error) {
	engine := r.engine()
	if engine != r.a.cloud {
		return engine.Rewrite(ctx, req)
	}
	var fallback rewriteAttempt
	if r.a.rewriter.Status().Installed {
		fallback = r.a.rewriter.RewriteFallback
	}
	return rewriteWithFallback(ctx, req, engine.Rewrite, fallback, func(reason string) {
		r.a.recordEntry(diagnostics.Entry{Event: "cloud_fallback", Reason: reason})
	})
}

func (r polishRouter) End(id contracts.Identity) {
	r.a.rewriter.End(id)
	r.a.cloud.End(id)
}

// applyCloud projects the cloud connection into the UI state. Switching the
// active provider restores that provider's model; disconnecting clears it.
func (a *App) applyCloud(s cloudpolish.Status) {
	a.state.Cloud = arion.Cloud{Phase: arion.CloudPhase(s.Phase), Provider: s.Provider, Email: s.Email, Models: s.Models,
		Listing: s.Listing, Failure: string(s.Failure), FailureProvider: s.FailureProvider, Saved: s.Saved}
	if s.Phase == cloudpolish.Connected {
		switch {
		case s.Provider != a.cloudProvider:
			a.cloudProvider = s.Provider
			a.rememberCloudModel(s.Model)
		case s.Model != "" && a.preferences().CloudModel == "":
			// The service started the provider on its default model.
			a.rememberCloudModel(s.Model)
		}
		return
	}
	if s.Phase == cloudpolish.Disconnected && a.cloudProvider != "" {
		a.cloudProvider = ""
		a.rememberCloudModel("")
	}
}

func (a *App) rememberCloudModel(model string) {
	prefs := a.preferences()
	if prefs.CloudModel != model {
		prefs.CloudModel = model
		a.savePreferences(prefs)
	}
	a.cloud.SetModel(model)
}

func (x actions) SignInDeepSeek() {
	language := string(x.a.preferences().UILanguage)
	go func() { _ = x.a.cloud.SignInDeepSeek(language) }()
}
func (x actions) SignInChatGPT()   { go func() { _ = x.a.cloud.SignInChatGPT() }() }
func (x actions) CancelCloud()     { x.a.cloud.Cancel() }
func (x actions) DisconnectCloud() { go func() { _ = x.a.cloud.Disconnect() }() }
func (x actions) ActivateCloud(provider string) {
	go func() { _ = x.a.cloud.Activate(provider) }()
}
func (x actions) ListCloudModels() {
	// Marked now, so the frames before the service reports do not ask again.
	x.a.state.Cloud.Listing = true
	go x.a.cloud.ListModels()
}
func (x actions) ConnectCloudKey(provider, key, baseURL string) {
	go func() { _ = x.a.cloud.ConnectKey(provider, key, baseURL) }()
}
