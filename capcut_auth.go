package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"
)

type ccCredentials struct {
	ClientID string        `json:"client_id"`
	Token    *oauth2.Token `json:"token"`
}

func ccHTTP() *http.Client {
	return &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func ccPath() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "vcut", "capcut", "oauth.json"), nil
}
func ccHasCredentials() bool {
	p, e := ccPath()
	return e == nil && regular(p)
}
func ccSave(path string, cred ccCredentials) error {
	d := filepath.Dir(path)
	if e := os.MkdirAll(d, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(d, ".oauth-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(cred)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}

func ccOAuth(endpoint, id, redirect string) *oauth2.Config {
	return &oauth2.Config{ClientID: id, RedirectURL: redirect, Scopes: []string{"capcut:mcp"}, Endpoint: oauth2.Endpoint{
		AuthURL: endpoint + "/oauth/authorize", TokenURL: endpoint + "/oauth/token", AuthStyle: oauth2.AuthStyleInParams,
	}}
}

func ccRegister(ctx context.Context, endpoint, redirect string) (string, error) {
	b, _ := json.Marshal(M{"client_name": "VCut Studio", "redirect_uris": []string{redirect}, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "scope": "capcut:mcp"})
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/oauth/register", bytes.NewReader(b))
	if e != nil {
		return "", e
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := ccHTTP().Do(req)
	if e != nil {
		return "", e
	}
	defer resp.Body.Close()
	var registration struct {
		ID string `json:"client_id"`
	}
	if resp.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&registration) != nil || registration.ID == "" {
		return "", fmt.Errorf("CapCut OAuth 客户端注册失败 (HTTP %d)", resp.StatusCode)
	}
	return registration.ID, nil
}

func ccBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if e := cmd.Start(); e != nil {
		return errors.New("无法打开默认浏览器")
	}
	go cmd.Wait()
	return nil
}

func ccLogin(ctx context.Context, endpoint string, open func(string) error) (ccCredentials, error) {
	var cred ccCredentials
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return cred, e
	}
	defer ln.Close()
	redirect := "http://" + ln.Addr().String() + "/oauth/callback"
	cred.ClientID, e = ccRegister(ctx, endpoint, redirect)
	if e != nil {
		return cred, e
	}
	cfg := ccOAuth(endpoint, cred.ClientID, redirect)
	state, verifier := uid(), oauth2.GenerateVerifier()
	codes := make(chan string, 1)
	srv := http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method != "GET" || r.Host != ln.Addr().String() || r.URL.Path != "/oauth/callback" || q.Get("state") != state {
			http.Error(w, "Invalid OAuth callback", 400)
			return
		}
		code := q.Get("code")
		if q.Get("error") != "" {
			code = ""
		}
		select {
		case codes <- code:
		default:
		}
		fmt.Fprint(w, "VCut received the CapCut response. Return to the terminal to check authorization.")
	})}
	defer srv.Close()
	go srv.Serve(ln)
	url := cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("resource", endpoint))
	if e = open(url); e != nil {
		return cred, e
	}
	select {
	case <-ctx.Done():
		return cred, ctx.Err()
	case code := <-codes:
		if code == "" {
			return cred, errors.New("未获得 CapCut 授权")
		}
		ctx = context.WithValue(ctx, oauth2.HTTPClient, ccHTTP())
		cred.Token, e = cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier), oauth2.SetAuthURLParam("resource", endpoint))
		if e != nil || !cred.Token.Valid() {
			return cred, errors.New("CapCut OAuth 令牌交换失败，请重新登录")
		}
		return cred, nil
	}
}

func ccAuth(ctx context.Context, op string) error {
	path, e := ccPath()
	if e != nil {
		return e
	}
	if op == "logout" {
		e = os.Remove(path)
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	fmt.Fprintln(os.Stderr, "请在浏览器中登录并授权 CapCut，5 分钟内有效。")
	cred, e := ccLogin(ctx, capcutURL, ccBrowser)
	if e != nil {
		return e
	}
	return ccSave(path, cred)
}

func ccToken(ctx context.Context, path, endpoint string) (*oauth2.Token, error) {
	missing := errors.New("请先运行 vcut capcut login 连接 CapCut")
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return nil, missing
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("CapCut 凭据文件需仅限当前用户访问")
	}
	b, e := os.ReadFile(path)
	var cred ccCredentials
	if e != nil || json.Unmarshal(b, &cred) != nil || cred.ClientID == "" || cred.Token == nil {
		return nil, missing
	}
	if cred.Token.Valid() {
		return cred.Token, nil
	}
	if cred.Token.RefreshToken == "" {
		return nil, missing
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, ccHTTP())
	fresh, e := ccOAuth(endpoint, cred.ClientID, "").TokenSource(ctx, cred.Token).Token()
	if e != nil || !fresh.Valid() {
		return nil, errors.New("CapCut 授权刷新失败，请检查网络或重新登录")
	}
	current, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(current, b) {
		return nil, errors.New("CapCut 授权已变更，请重新检查账号")
	}
	cred.Token = fresh
	if e = ccSave(path, cred); e != nil {
		return nil, e
	}
	return fresh, nil
}

func ccAuthorized(ctx context.Context) (*mcp.ClientSession, error) {
	path, e := ccPath()
	if e != nil {
		return nil, e
	}
	token, e := ccToken(ctx, path, capcutURL)
	if e != nil {
		return nil, e
	}
	h := ccHTTP()
	h.Transport = &oauth2.Transport{Source: oauth2.StaticTokenSource(token)}
	c, e := ccConnect(ctx, capcutURL, h)
	if e != nil {
		return nil, errors.New("CapCut 连接失败，请检查网络与授权")
	}
	return c, nil
}
