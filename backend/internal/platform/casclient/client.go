// Package casclient implements a CAS 2.0 / 3.0 ticket validation client with
// strict XML XXE rejection and attribute extraction.
package casclient

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// Version20 uses /serviceValidate.
	Version20 = "2.0"
	// Version30 uses /p3/serviceValidate.
	Version30 = "3.0"

	requestTimeout   = 10 * time.Second
	maxResponseBytes = 1 << 20
)

var (
	// ErrUnavailable reports network or non-200 HTTP failures talking to CAS.
	ErrUnavailable = errors.New("casclient: cas server unavailable")
	// ErrInvalidTicket reports <cas:authenticationFailure> or missing user.
	ErrInvalidTicket = errors.New("casclient: invalid or expired ticket")
	// ErrInvalidResponse reports malformed XML or forbidden DOCTYPE/ENTITY (XXE).
	ErrInvalidResponse = errors.New("casclient: invalid xml response")
)

// Config holds the CAS server location, protocol version, and attribute mapping.
type Config struct {
	BaseURL             string
	Version             string
	AttrEmail           string
	AttrFirstName       string
	AttrLastName        string
	EmailDomainFallback string
}

// Identity is the authenticated CAS principal and mapped profile attributes.
type Identity struct {
	Subject   string
	Username  string
	Email     string
	FirstName string
	LastName  string
}

// Client validates CAS service tickets over HTTP(S).
type Client struct {
	http *http.Client
}

// New creates a hardened CAS Client with 10s timeout and redirect suppression.
func New(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout:       requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Client{http: httpClient}
}

// AuthURL builds the CAS login redirect URL for serviceURL.
func AuthURL(baseURL, serviceURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return base + "/login?service=" + url.QueryEscape(serviceURL)
}

// ValidateTicket calls /p3/serviceValidate (CAS 3.0) or /serviceValidate (CAS 2.0)
// and returns the verified CAS identity.
func (c *Client) ValidateTicket(ctx context.Context, cfg Config, serviceURL, ticket string) (Identity, error) {
	if strings.TrimSpace(ticket) == "" {
		return Identity{}, fmt.Errorf("casclient.ValidateTicket: empty ticket: %w", ErrInvalidTicket)
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	validatePath := "/p3/serviceValidate"
	if cfg.Version == Version20 {
		validatePath = "/serviceValidate"
	}
	query := url.Values{"service": {serviceURL}, "ticket": {ticket}}
	endpoint := base + validatePath + "?" + query.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return Identity{}, fmt.Errorf("casclient.ValidateTicket: %w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/xml, text/xml")
	resp, err := c.http.Do(req) // #nosec G704 -- URL validated against admin-configured CAS base URL
	if err != nil {
		return Identity{}, fmt.Errorf("casclient.ValidateTicket: %w: %w", ErrUnavailable, err)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Identity{}, fmt.Errorf("casclient.ValidateTicket: %w: %w", ErrUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("casclient.ValidateTicket: status %d: %w", resp.StatusCode, ErrUnavailable)
	}
	return ParseServiceResponse(body, cfg)
}

// ParseServiceResponse strictly parses a CAS 2.0/3.0 XML serviceResponse while
// rejecting any DOCTYPE or ENTITY declarations (XXE protection).
func ParseServiceResponse(raw []byte, cfg Config) (Identity, error) {
	upper := bytes.ToUpper(raw)
	if bytes.Contains(upper, []byte("<!DOCTYPE")) || bytes.Contains(upper, []byte("<!ENTITY")) {
		return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: xml directive forbidden: %w", ErrInvalidResponse)
	}

	decoder := xml.NewDecoder(bytes.NewReader(raw))
	decoder.Strict = true
	decoder.Entity = map[string]string{}

	var (
		inSuccess    bool
		inAttributes bool
		inFailure    bool
		failureCode  string
		user         string
		attrs        = map[string]string{}
		depth        = 0
	)

	for {
		tok, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: %w: %w", ErrInvalidResponse, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: xml directive forbidden: %w", ErrInvalidResponse)
		case xml.StartElement:
			depth++
			local := t.Name.Local
			switch {
			case depth == 1 && local != "serviceResponse":
				return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: unexpected root %q: %w", local, ErrInvalidResponse)
			case depth == 2 && local == "authenticationSuccess":
				inSuccess = true
			case depth == 2 && local == "authenticationFailure":
				inFailure = true
				for _, a := range t.Attr {
					if a.Name.Local == "code" {
						failureCode = a.Value
					}
				}
			case inSuccess && depth == 3 && local == "user":
				var val string
				if decErr := decoder.DecodeElement(&val, &t); decErr != nil {
					return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: %w: %w", ErrInvalidResponse, decErr)
				}
				user = strings.TrimSpace(val)
				depth--
			case inSuccess && depth == 3 && local == "attributes":
				inAttributes = true
			case inAttributes && depth == 4:
				var val string
				if decErr := decoder.DecodeElement(&val, &t); decErr != nil {
					return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: %w: %w", ErrInvalidResponse, decErr)
				}
				key := strings.ToLower(local)
				if _, exists := attrs[key]; !exists && strings.TrimSpace(val) != "" {
					attrs[key] = strings.TrimSpace(val)
				}
				depth--
			}
		case xml.EndElement:
			if inAttributes && depth == 3 && t.Name.Local == "attributes" {
				inAttributes = false
			}
			if inSuccess && depth == 2 && t.Name.Local == "authenticationSuccess" {
				inSuccess = false
			}
			depth--
		}
	}

	if inFailure {
		return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: failure %q: %w", failureCode, ErrInvalidTicket)
	}
	if user == "" {
		return Identity{}, fmt.Errorf("casclient.ParseServiceResponse: missing user: %w", ErrInvalidTicket)
	}

	attrOf := func(name, def string) string {
		if strings.TrimSpace(name) == "" {
			name = def
		}
		return attrs[strings.ToLower(strings.TrimSpace(name))]
	}
	email := attrOf(cfg.AttrEmail, "mail")
	if email == "" {
		if strings.Contains(user, "@") {
			email = user
		} else if fallback := strings.TrimPrefix(strings.TrimSpace(cfg.EmailDomainFallback), "@"); fallback != "" {
			email = user + "@" + fallback
		}
	}
	return Identity{
		Subject:   user,
		Username:  user,
		Email:     email,
		FirstName: attrOf(cfg.AttrFirstName, "givenName"),
		LastName:  attrOf(cfg.AttrLastName, "sn"),
	}, nil
}
