package googleoidc_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc/oidctest"
)

const redirectURI = "https://lms.example.test/callback"

var budi = oidctest.User{
	Subject: "1098", Email: "budi@example.test", GivenName: "Budi", FamilyName: "Santoso", Name: "Budi Santoso",
}

// signIn walks through the flow and returns what is left to redeem.
func signIn(t *testing.T, google *oidctest.Google, client *googleoidc.Client, tamper oidctest.Tamper) googleoidc.Exchange {
	t.Helper()
	var secrets [3]string
	for i := range secrets {
		secret, err := googleoidc.NewSecret()
		if err != nil {
			t.Fatalf("NewSecret: %v", err)
		}
		secrets[i] = secret
	}
	state, nonce, verifier := secrets[0], secrets[1], secrets[2]
	authURL := client.AuthURL(googleoidc.AuthRequest{
		ClientID: oidctest.ClientID, RedirectURI: redirectURI, State: state, Nonce: nonce, CodeVerifier: verifier,
	})
	if strings.Contains(authURL, verifier) {
		t.Error("the code verifier is in the address")
	}
	back := google.SignIn(t, authURL, budi, tamper)
	if back.Query().Get("state") != state {
		t.Errorf("state = %q, want %q", back.Query().Get("state"), state)
	}
	return googleoidc.Exchange{
		ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret, RedirectURI: redirectURI,
		CodeVerifier: verifier, Code: back.Query().Get("code"), Nonce: nonce,
	}
}

func TestIdentify(t *testing.T) {
	t.Parallel()
	google := oidctest.Start(t)
	client := googleoidc.New(googleoidc.Options{Endpoints: google.Endpoints})
	exchange := signIn(t, google, client, oidctest.Tamper{})
	who, err := client.Identify(t.Context(), exchange)
	if err != nil {
		t.Fatalf("Identify: %v", err)
	}
	want := googleoidc.Identity{
		Subject: budi.Subject, Email: budi.Email, GivenName: "Budi", FamilyName: "Santoso", Name: "Budi Santoso",
	}
	if who != want {
		t.Errorf("identity = %+v, want %+v", who, want)
	}
	// Google redeems a code once.
	if _, err = client.Identify(t.Context(), exchange); !errors.Is(err, googleoidc.ErrRejected) || !strings.Contains(err.Error(), "invalid_grant") {
		t.Errorf("second time: %v, want ErrRejected with the reason", err)
	}
}

func TestIdentifyRefusesTokens(t *testing.T) {
	t.Parallel()
	google := oidctest.Start(t)
	client := googleoidc.New(googleoidc.Options{Endpoints: google.Endpoints})
	claim := func(name string, value any) oidctest.Tamper {
		return oidctest.Tamper{Claims: func(claims jwt.MapClaims) {
			if value == nil {
				delete(claims, name)
				return
			}
			claims[name] = value
		}}
	}
	for name, tt := range map[string]struct {
		tamper oidctest.Tamper
		want   error
	}{
		"issuer without scheme":      {claim("iss", "accounts.google.com"), nil},
		"other issuer":               {claim("iss", "https://accounts.google.com.evil.test"), googleoidc.ErrInvalidToken},
		"no issuer":                  {claim("iss", nil), googleoidc.ErrInvalidToken},
		"other audience":             {claim("aud", "someone-else"), googleoidc.ErrInvalidToken},
		"more audiences":             {claim("aud", []string{oidctest.ClientID, "someone-else"}), googleoidc.ErrInvalidToken},
		"no audience":                {claim("aud", nil), googleoidc.ErrInvalidToken},
		"expired":                    {claim("exp", time.Now().Add(-time.Second).Unix()), googleoidc.ErrInvalidToken},
		"no expiry":                  {claim("exp", nil), googleoidc.ErrInvalidToken},
		"other nonce":                {claim("nonce", "another"), googleoidc.ErrInvalidToken},
		"no nonce":                   {claim("nonce", nil), googleoidc.ErrInvalidToken},
		"no subject":                 {claim("sub", ""), googleoidc.ErrInvalidToken},
		"unverified email":           {claim("email_verified", false), googleoidc.ErrEmailUnverified},
		"no word on the email":       {claim("email_verified", nil), googleoidc.ErrEmailUnverified},
		"email verified as a string": {claim("email_verified", "true"), googleoidc.ErrEmailUnverified},
		"no email":                   {claim("email", nil), googleoidc.ErrEmailUnverified},
		"forged signature":           {oidctest.Tamper{Forge: true}, googleoidc.ErrInvalidToken},
		"no signature":               {oidctest.Tamper{Method: jwt.SigningMethodNone}, googleoidc.ErrInvalidToken},
		"public key as secret":       {oidctest.Tamper{Method: jwt.SigningMethodHS256}, googleoidc.ErrInvalidToken},
	} {
		who, err := client.Identify(t.Context(), signIn(t, google, client, tt.tamper))
		if !errors.Is(err, tt.want) || (tt.want == nil) != (who.Subject != "") {
			t.Errorf("%s: identity = %+v, err = %v, want %v", name, who, err, tt.want)
		}
	}
}

func TestIdentifyRefusesExchanges(t *testing.T) {
	t.Parallel()
	google := oidctest.Start(t)
	client := googleoidc.New(googleoidc.Options{Endpoints: google.Endpoints})
	for name, tt := range map[string]struct {
		change func(*googleoidc.Exchange)
		reason string
	}{
		"other verifier":     {func(e *googleoidc.Exchange) { e.CodeVerifier = "guess" }, "invalid_grant"},
		"other redirect uri": {func(e *googleoidc.Exchange) { e.RedirectURI += "/x" }, "invalid_grant"},
		"wrong secret":       {func(e *googleoidc.Exchange) { e.ClientSecret = "not-the-secret" }, "invalid_client"},
	} {
		exchange := signIn(t, google, client, oidctest.Tamper{})
		tt.change(&exchange)
		_, err := client.Identify(t.Context(), exchange)
		if !errors.Is(err, googleoidc.ErrRejected) || !strings.Contains(err.Error(), tt.reason) {
			t.Errorf("%s: err = %v, want ErrRejected with %s", name, err, tt.reason)
		}
		if err != nil && (strings.Contains(err.Error(), exchange.Code) || strings.Contains(err.Error(), exchange.ClientSecret)) {
			t.Errorf("%s: the error tells a secret: %v", name, err)
		}
	}

	exchange := signIn(t, google, client, oidctest.Tamper{})
	google.FailWith(http.StatusBadGateway)
	if _, err := client.Identify(t.Context(), exchange); !errors.Is(err, googleoidc.ErrUnavailable) {
		t.Errorf("bad gateway: err = %v, want ErrUnavailable", err)
	}
	google.FailWith(0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.Identify(ctx, exchange); !errors.Is(err, googleoidc.ErrUnavailable) {
		t.Errorf("cancelled: err = %v, want ErrUnavailable", err)
	}
}

func TestKeysAreCached(t *testing.T) {
	t.Parallel()
	google := oidctest.Start(t)
	var offset atomic.Int64
	client := googleoidc.New(googleoidc.Options{
		Endpoints: google.Endpoints,
		Now:       func() time.Time { return time.Now().Add(time.Duration(offset.Load())) },
	})
	identify := func(wantFetches int) {
		t.Helper()
		if _, err := client.Identify(t.Context(), signIn(t, google, client, oidctest.Tamper{})); err != nil {
			t.Fatalf("Identify: %v", err)
		}
		if got := google.KeyFetches(); got != wantFetches {
			t.Errorf("keys fetched %d times, want %d", got, wantFetches)
		}
	}

	// A class that signs in at once fetches them once.
	exchanges := make([]googleoidc.Exchange, 8)
	for i := range exchanges {
		exchanges[i] = signIn(t, google, client, oidctest.Tamper{})
	}
	var wg sync.WaitGroup
	for _, exchange := range exchanges {
		wg.Go(func() {
			if _, err := client.Identify(t.Context(), exchange); err != nil {
				t.Errorf("Identify: %v", err)
			}
		})
	}
	wg.Wait()
	identify(1)
	// A key it has not seen makes it look again.
	google.Rotate(t)
	identify(2)
	identify(2)
	// And so does time: a withdrawn key does not stay valid.
	offset.Store(int64(59 * time.Minute))
	identify(2)
	offset.Store(int64(61 * time.Minute))
	if _, err := client.Identify(t.Context(), signIn(t, google, client, oidctest.Tamper{Claims: func(c jwt.MapClaims) {
		c["exp"] = time.Now().Add(3 * time.Hour).Unix()
	}})); err != nil {
		t.Fatalf("Identify: %v", err)
	}
	if got := google.KeyFetches(); got != 3 {
		t.Errorf("keys fetched %d times, want 3", got)
	}
}
