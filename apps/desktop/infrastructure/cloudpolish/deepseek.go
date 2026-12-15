package cloudpolish

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"time"

	"arion.local/desktop/internal/account"
	"arion.local/desktop/internal/oauthloopback"
)

// The DeepSeek Harness account protocol uses PKCE and a platform grant.
// It has no OAuth refresh endpoint. Only the two fixed origins may see it.
const (
	deepSeekPlatform = "https://platform.deepseek.com"
	deepSeekAPI      = "https://api.deepseek.com"
	deepSeekHeader   = "X-Dsh-Auth-Token"
	deepSeekDevice   = "cloud-polish/deepseek-device"
)

func validGrant(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range token {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func (s *Service) deepSeekClient() *http.Client {
	// Go forwards custom headers to redirects, including cross-origin ones.
	return &http.Client{Transport: s.client.Transport, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *Service) deepSeekHeaders() http.Header {
	h := make(http.Header)
	platform := map[string]string{"darwin": "desktop-mac", "windows": "desktop-win", "linux": "desktop-linux"}[runtime.GOOS]
	h.Set("X-Client-Platform", platform)
	h.Set("X-Client-Version", s.version)
	h.Set("User-Agent", "Arion/"+s.version)
	return h
}

func deepSeekPage(raw, path string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme+"://"+u.Host == deepSeekPlatform && u.User == nil && u.EscapedPath() == path && u.Fragment == ""
}

// deepSeekRequest decodes both status levels. Never propagate response
// bodies, callback parameters or server-provided URLs to diagnostics.
func (s *Service) deepSeekRequest(ctx context.Context, locale, path string, payload map[string]string, token string, out any) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return fail(CodeSignIn, err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekPlatform+"/auth-api/v0/"+path, body)
	if err != nil {
		return fail(CodeSignIn, err)
	}
	req.Header = s.deepSeekHeaders()
	_, offset := time.Now().Zone()
	req.Header.Set("X-Client-Timezone-Offset", strconv.Itoa(offset))
	req.Header.Set("X-Client-Locale", locale)
	req.Header.Set("X-Client-Bundle-Id", "")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set(deepSeekHeader, token)
	}
	res, err := s.deepSeekClient().Do(req)
	if ctx.Err() != nil {
		if res != nil {
			res.Body.Close()
		}
		return stopped(ctx)
	}
	if err != nil {
		return fail(CodeNetwork, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return fail(CodeRejected, errors.New("platform denied authorization"))
	}
	if res.StatusCode != http.StatusOK {
		return fail(CodeSignIn, fmt.Errorf("platform HTTP %d", res.StatusCode))
	}
	var envelope struct {
		Code *int `json:"code"`
		Data struct {
			Code *int            `json:"biz_code"`
			Body json.RawMessage `json:"biz_data"`
		} `json:"data"`
	}
	const maxResponse = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if ctx.Err() != nil {
		return stopped(ctx)
	}
	if err != nil {
		return fail(CodeNetwork, err)
	}
	if len(raw) > maxResponse || json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil || *envelope.Code != 0 || envelope.Data.Code == nil || *envelope.Data.Code != 0 ||
		(out != nil && json.Unmarshal(envelope.Data.Body, out) != nil) {
		return fail(CodeSignIn, errors.New("invalid platform response"))
	}
	return nil
}

// A random, profile-scoped device identifier replaces hardware identifiers.
func (s *Service) deepSeekDeviceID() (string, error) {
	id, err := s.secrets.Get(deepSeekDevice)
	if !errors.Is(err, account.ErrNotFound) {
		return id, err
	}
	var data [16]byte
	rand.Read(data[:])
	data[6] = data[6]&0x0f | 0x40
	data[8] = data[8]&0x3f | 0x80
	id = fmt.Sprintf("%x-%x-%x-%x-%x", data[:4], data[4:6], data[6:8], data[8:10], data[10:])
	return id, s.secrets.Put(deepSeekDevice, id)
}

// SignInDeepSeek authorizes a Platform account independently of the API key.
func (s *Service) SignInDeepSeek(language string) error {
	ctx, generation := s.begin(SigningIn, DeepSeekAccount)
	locale := "en_US"
	if language == "zh-CN" {
		locale = "zh_CN"
	}
	c, err := s.deepSeekGrant(ctx, locale)
	if err != nil {
		return s.end(generation, err)
	}
	return s.connect(ctx, generation, c, nil)
}

func (s *Service) deepSeekGrant(parent context.Context, locale string) (Credential, error) {
	ctx, cancel := context.WithTimeout(parent, signInTimeout)
	defer cancel()
	verifier, challenge, err := oauthloopback.NewPKCE()
	if err != nil {
		return Credential{}, fail(CodeSignIn, err)
	}
	state, err := oauthloopback.NewState()
	if err != nil {
		return Credential{}, fail(CodeSignIn, err)
	}
	srv, redirect, err := oauthloopback.Start(ctx, "127.0.0.1:0", "/oauth/callback", s.page, state)
	if err != nil {
		if ctx.Err() != nil {
			return Credential{}, stopped(ctx)
		}
		return Credential{}, fail(CodeSignIn, err)
	}
	defer srv.Close()
	var init struct {
		URL     string `json:"authorize_url"`
		ID      string `json:"authorize_id"`
		Expires int64  `json:"expires_in"`
	}
	err = s.deepSeekRequest(ctx, locale, "dsh/auth_init", map[string]string{
		"code_challenge": challenge, "code_challenge_method": "S256", "state": state,
		"redirect_uri": redirect, "locale": locale, "login_source": "desktop",
	}, "", &init)
	if err != nil {
		return Credential{}, err
	}
	if !deepSeekPage(init.URL, "/dsh/authorize") || init.ID == "" || init.Expires <= 0 {
		return Credential{}, fail(CodeSignIn, errors.New("invalid authorization destination"))
	}
	ctx, expire := context.WithTimeout(ctx, time.Duration(min(init.Expires, int64(signInTimeout/time.Second)))*time.Second)
	defer expire()
	defer func() {
		if ctx.Err() != nil {
			// Remote cleanup cannot undo local cancellation.
			cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			_ = s.deepSeekRequest(cleanup, locale, "dsh/auth_cancel", map[string]string{"authorize_id": init.ID, "code_verifier": verifier}, "", nil)
		}
	}()
	if err := s.browser(init.URL); err != nil {
		return Credential{}, fail(CodeSignIn, err)
	}
	cb, err := srv.Wait(ctx)
	if err != nil {
		return Credential{}, stopped(ctx)
	}
	if cb.Error != "" || cb.Code == "" || !oauthloopback.MatchState(state, cb.State) {
		return Credential{}, fail(CodeSignIn, errors.New("invalid authorization callback"))
	}
	id, err := s.deepSeekDeviceID()
	if err != nil || id == "" {
		return Credential{}, fail(CodeStore, err)
	}
	var grant struct {
		Token string `json:"token"`
		URL   string `json:"authorized_url"`
	}
	err = s.deepSeekRequest(ctx, locale, "dsh/auth_exchange", map[string]string{
		"code": cb.Code, "code_verifier": verifier, "redirect_uri": redirect,
		"device_id": id, "device_model": runtime.GOOS + "-" + runtime.GOARCH, "os_version": deviceOSVersion(),
	}, "", &grant)
	if ctx.Err() != nil {
		return Credential{}, stopped(ctx)
	}
	if err != nil {
		return Credential{}, err
	}
	if !validGrant(grant.Token) || !deepSeekPage(grant.URL, "/dsh/authorized") {
		return Credential{}, fail(CodeSignIn, errors.New("invalid account grant"))
	}
	return Credential{Provider: DeepSeekAccount, AccountToken: grant.Token}, nil
}
