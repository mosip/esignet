package esignet

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mosip/esignet/api-test/internal/result"
)

// fakeWallet answers the wallet step: poll after the first sighting, then confirm with a code.
type fakeWallet struct {
	steps []WalletStep
}

func (f *fakeWallet) WalletStep(_ context.Context, step WalletStep, record func(result.HTTPCall)) (string, map[string]string, error) {
	f.steps = append(f.steps, step)
	if step.UserCodeRequired {
		return "action_wallet_confirm", map[string]string{"user_code": "482913"}, nil
	}
	record(result.HTTPCall{Label: "wallet: GET request object", Method: http.MethodGet, Status: http.StatusOK})
	return "action_wallet_poll", nil, nil
}

// walletFlowServer is an eSignet stand-in whose flow goes ACR choice -> wallet step -> user code ->
// COMPLETE, recording each /flow/execute body.
func walletFlowServer(t *testing.T) (*httptest.Server, *[]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var bodies []map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/authorize", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?authId=auth-1&executionId=exec-1", http.StatusFound)
	})
	mux.HandleFunc("POST /flow/execute", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		bodies = append(bodies, b)
		n := len(bodies)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		walletActions := `[{"ref":"action_wallet_confirm"},{"ref":"action_wallet_poll"},{"ref":"BACK_BUTTON"}]`
		userCodeInput := `[{"identifier":"user_code"}]`
		switch n {
		case 1: // ACR choice
			_, _ = w.Write([]byte(`{"flowStatus":"INCOMPLETE","challengeToken":"c1","data":{"actions":[{"ref":"acr_otp"},{"ref":"acr_wallet"}]}}`))
		case 2: // wallet step: QR data
			_, _ = w.Write([]byte(`{"flowStatus":"INCOMPLETE","challengeToken":"c2","data":{"inputs":` + userCodeInput +
				`,"actions":` + walletActions + `,"additionalData":{"openid4vpWalletUri":"openid4vp://?request_uri=x","openid4vpBinding":"bind-1"}}}`))
		case 3: // wallet finished on another device
			_, _ = w.Write([]byte(`{"flowStatus":"INCOMPLETE","challengeToken":"c3","data":{"inputs":` + userCodeInput +
				`,"actions":` + walletActions + `,"additionalData":{"openid4vpUserCodeRequired":"true"}}}`))
		default:
			_, _ = w.Write([]byte(`{"flowStatus":"COMPLETE","assertion":"assert-1"}`))
		}
	})
	mux.HandleFunc("POST /oauth2/auth/callback", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"redirect_uri":"https://rp.example/cb?code=abc&state=s"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &bodies
}

func TestDriverHandsTheWalletStepToTheWallet(t *testing.T) {
	srv, bodies := walletFlowServer(t)
	fw := &fakeWallet{}
	d := New(map[string]string{}, AuthFactorTokens("wallet"), true, 5*time.Second)
	d.SetWalletHandler(fw)

	fr := d.Run(context.Background(), srv.URL, srv.URL+"/oauth2/authorize")
	if !fr.OK() {
		t.Fatalf("flow failed: %s", fr.Error)
	}

	if len(fw.steps) != 2 {
		t.Fatalf("wallet called %d times, want 2 (QR step, user-code step)", len(fw.steps))
	}
	if s := fw.steps[0]; s.DeepLink != "openid4vp://?request_uri=x" || s.Binding != "bind-1" || s.UserCodeRequired ||
		strings.Join(s.Actions, ",") != "action_wallet_confirm,action_wallet_poll,BACK_BUTTON" {
		t.Errorf("first wallet step = %+v", s)
	}
	if !fw.steps[1].UserCodeRequired {
		t.Errorf("second wallet step = %+v, want UserCodeRequired", fw.steps[1])
	}

	b := *bodies
	if b[1]["action"] != "acr_wallet" {
		t.Errorf("ACR step submitted %v, want acr_wallet (auth_factor wallet)", b[1]["action"])
	}
	if b[2]["action"] != "action_wallet_poll" || b[2]["inputs"] != nil {
		t.Errorf("wallet step submitted %v with inputs %v, want action_wallet_poll and no inputs", b[2]["action"], b[2]["inputs"])
	}
	in, _ := b[3]["inputs"].(map[string]any)
	if b[3]["action"] != "action_wallet_confirm" || in["user_code"] != "482913" {
		t.Errorf("user-code step submitted %v %v", b[3]["action"], b[3]["inputs"])
	}

	// The wallet's own HTTP exchange sits in the trace between the flow calls that surround it.
	var labels []string
	for _, c := range fr.Calls {
		labels = append(labels, c.Label)
	}
	got := strings.Join(labels, " | ")
	if !strings.Contains(got, "flow/execute #1 | wallet: GET request object | flow/execute #2") {
		t.Errorf("call trace %q does not interleave the wallet call", got)
	}
	for i, c := range fr.Calls {
		if c.Seq != i+1 {
			t.Errorf("call %d (%s) has Seq %d", i, c.Label, c.Seq)
		}
	}
}

func TestDriverWithoutWalletFailsAtTheWalletStep(t *testing.T) {
	srv, _ := walletFlowServer(t)
	d := New(map[string]string{}, AuthFactorTokens("wallet"), true, 5*time.Second)
	fr := d.Run(context.Background(), srv.URL, srv.URL+"/oauth2/authorize")
	if fr.OK() || !strings.Contains(fr.Error, "no wallet is configured") {
		t.Fatalf("flow error %q, want the missing-wallet error", fr.Error)
	}
}

func TestFlowTerminatedErrorCarriesTheCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/authorize" {
			http.Redirect(w, r, "/login?authId=a&executionId=e", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"flowStatus":"ERROR","error":{"code":"FET-1079","message":{"defaultValue":"verification failed"}}}`))
	}))
	defer srv.Close()
	fr := New(map[string]string{}, nil, true, 5*time.Second).Run(context.Background(), srv.URL, srv.URL+"/oauth2/authorize")
	if want := `flow terminated with status "ERROR": FET-1079 (verification failed)`; fr.Error != want {
		t.Fatalf("error %q, want %q", fr.Error, want)
	}
}

func TestAuthFactorTokensWallet(t *testing.T) {
	for _, f := range []string{"wallet", "Linked-Wallet", "linked_wallet"} {
		if got := AuthFactorTokens(f); len(got) != 1 || got[0] != "wallet" {
			t.Errorf("AuthFactorTokens(%q) = %v", f, got)
		}
	}
}
