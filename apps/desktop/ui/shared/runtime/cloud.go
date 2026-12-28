package runtime

// CloudPhase is the cloud polishing connection's lifecycle.
type CloudPhase string

const (
	CloudDisconnected CloudPhase = "disconnected"
	CloudSigningIn    CloudPhase = "signing_in"
	CloudVerifying    CloudPhase = "verifying"
	CloudConnected    CloudPhase = "connected"
)

// Cloud providers. Account and API key connections have distinct IDs. Their names are in config.
const (
	CloudChatGPT         = "chatgpt"
	CloudDeepSeekAccount = "deepseek-account"
	CloudOpenAI          = "openai"
	CloudAnthropic       = "anthropic"
	CloudGoogle          = "google"
	CloudDeepSeek        = "deepseek"
	CloudOpenRouter      = "openrouter"
	CloudTrustedRouter   = "trustedrouter"
	// CloudOpenAICompatible and CloudAnthropicCompatible take a base URL
	// plus an API key. Their wire protocols match the fixed providers.
	CloudOpenAICompatible    = "openai-compatible"
	CloudAnthropicCompatible = "anthropic-compatible"
)

// CloudAccount reports providers that sign in through the browser.
func CloudAccount(id string) bool { return id == CloudChatGPT || id == CloudDeepSeekAccount }

// CloudConfigured allows onboarding to continue offline with a restored
// model. An unresolved failure for that connection still needs attention.
func CloudConfigured(s *State) bool {
	c := s.Cloud
	return c.Phase == CloudConnected && c.Provider != "" && s.Preferences.CloudModel != "" &&
		(c.Failure == "" || (c.FailureProvider != "" && c.FailureProvider != c.Provider))
}

// CloudKeyProviders are the API key providers in picker order.
var CloudKeyProviders = []string{CloudOpenAI, CloudAnthropic, CloudGoogle, CloudDeepSeek, CloudOpenRouter, CloudTrustedRouter, CloudOpenAICompatible, CloudAnthropicCompatible}

// CloudNeedsBase reports a provider that asks for a base URL.
func CloudNeedsBase(id string) bool {
	return id == CloudOpenAICompatible || id == CloudAnthropicCompatible
}

// Cloud is the connected provider, its models and the last failure.
type Cloud struct {
	Phase CloudPhase
	// Provider is the connected provider, or the one being connected.
	Provider string
	// Email names the ChatGPT account.
	Email   string
	Models  []string
	Listing bool
	// Saved lists providers whose credentials are still stored. The active
	// provider is Provider while Phase is connected.
	Saved []string
	// Failure is one of CloudCodes; empty when the last attempt worked.
	Failure string
	// FailureProvider is the provider Failure belongs to. A key or sign-in
	// failure names the provider that was tried, which may differ from
	// Provider when a previous connection was restored. Empty when the
	// failure names no provider.
	FailureProvider string
}

// Busy reports a sign-in or key check in flight.
func (c Cloud) Busy() bool { return c.Phase == CloudSigningIn || c.Phase == CloudVerifying }

// Cloud.Failure values views map to copy. They equal the cloud polishing
// service's codes.
const (
	CloudCodeSignIn         = "SIGN_IN"
	CloudCodeCancelled      = "CANCELLED"
	CloudCodeTimeout        = "TIMEOUT"
	CloudCodePortInUse      = "PORT_IN_USE"
	CloudCodeNoSubscription = "NO_SUBSCRIPTION"
	CloudCodeRejected       = "REJECTED"
	CloudCodeAddress        = "ADDRESS"
	CloudCodeNetwork        = "NETWORK"
	CloudCodeStore          = "SECURE_STORE"
	CloudCodeModels         = "MODELS"
)

// CloudCodes lists every Failure the service reports.
var CloudCodes = []string{CloudCodeSignIn, CloudCodeCancelled, CloudCodeTimeout, CloudCodePortInUse, CloudCodeNoSubscription,
	CloudCodeRejected, CloudCodeAddress, CloudCodeNetwork, CloudCodeStore, CloudCodeModels}

// PolishAvailable reports whether polishing can run with the chosen
// engine: the cloud everywhere, on device only where the runtime ships.
func PolishAvailable(s *State) bool {
	return s.Preferences.PolishEngine == PolishCloud || s.Polish.State != PolishUnsupported
}

// PolishOn reports polishing chosen and available.
func PolishOn(s *State) bool { return s.Preferences.Polish && PolishAvailable(s) }
