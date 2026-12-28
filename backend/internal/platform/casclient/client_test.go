package casclient_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
)

func TestCAS30And20Validation(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeXML := func(payload string) {
			if _, writeErr := w.Write([]byte(payload)); writeErr != nil {
				t.Errorf("write xml: %v", writeErr)
			}
		}
		ticket := r.URL.Query().Get("ticket")
		switch {
		case r.URL.Path == "/p3/serviceValidate" && ticket == "ST-ok-30":
			writeXML(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>jdoe</cas:user>
    <cas:attributes>
      <cas:mail>jdoe@campus.edu</cas:mail>
      <cas:givenName>Jane</cas:givenName>
      <cas:sn>Doe</cas:sn>
    </cas:attributes>
  </cas:authenticationSuccess>
</cas:serviceResponse>`)
		case r.URL.Path == "/serviceValidate" && ticket == "ST-ok-20":
			writeXML(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>andi.wijaya</cas:user>
  </cas:authenticationSuccess>
</cas:serviceResponse>`)
		case ticket == "ST-xxe":
			writeXML(`<?xml version="1.0"?>
<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess><cas:user>&xxe;</cas:user></cas:authenticationSuccess>
</cas:serviceResponse>`)
		default:
			writeXML(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationFailure code="INVALID_TICKET">Ticket not recognized</cas:authenticationFailure>
</cas:serviceResponse>`)
		}
	}))
	t.Cleanup(srv.Close)

	client := casclient.New(nil)

	// CAS 3.0 with attributes
	id30, err := client.ValidateTicket(t.Context(), casclient.Config{
		BaseURL: srv.URL, Version: casclient.Version30,
		AttrEmail: "mail", AttrFirstName: "givenName", AttrLastName: "sn",
	}, "https://lms.test/cb", "ST-ok-30")
	if err != nil {
		t.Fatalf("CAS 3.0 failed: %v", err)
	}
	if id30.Subject != "jdoe" || id30.Email != "jdoe@campus.edu" || id30.FirstName != "Jane" || id30.LastName != "Doe" {
		t.Fatalf("CAS 3.0 identity = %+v", id30)
	}

	// CAS 2.0 with domain fallback
	id20, err := client.ValidateTicket(t.Context(), casclient.Config{
		BaseURL: srv.URL, Version: casclient.Version20, EmailDomainFallback: "campus.edu",
	}, "https://lms.test/cb", "ST-ok-20")
	if err != nil {
		t.Fatalf("CAS 2.0 failed: %v", err)
	}
	if id20.Subject != "andi.wijaya" || id20.Email != "andi.wijaya@campus.edu" {
		t.Fatalf("CAS 2.0 identity = %+v", id20)
	}

	// Invalid ticket -> ErrInvalidTicket
	if _, err = client.ValidateTicket(t.Context(), casclient.Config{
		BaseURL: srv.URL, Version: casclient.Version30,
	}, "https://lms.test/cb", "ST-invalid"); !errors.Is(err, casclient.ErrInvalidTicket) {
		t.Errorf("invalid ticket err = %v, want ErrInvalidTicket", err)
	}

	// XXE payload -> hard rejected with ErrInvalidResponse
	if _, err = client.ValidateTicket(t.Context(), casclient.Config{
		BaseURL: srv.URL, Version: casclient.Version30,
	}, "https://lms.test/cb", "ST-xxe"); !errors.Is(err, casclient.ErrInvalidResponse) {
		t.Errorf("xxe err = %v, want ErrInvalidResponse", err)
	}
}
