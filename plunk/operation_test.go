package plunk

import (
	"errors"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDocumentedResourceOperationLayerTriad(t *testing.T) {
	t.Parallel()
	cases := []struct {
		wantErr error
		route   Route
		name    string
		path    string
		method  exchange.Method
	}{
		{name: "send email", route: Route{Operation: SendEmail}, path: "/v1/send", method: exchange.MethodPost, wantErr: nil},
		{name: "upsert contact", route: Route{Operation: UpsertContact}, path: "/contacts", method: exchange.MethodPost, wantErr: nil},
		{name: "list contacts", route: Route{Operation: ListContacts}, path: "/contacts", method: exchange.MethodGet, wantErr: nil},
		{name: "read contact", route: Route{ReadContact, "cnt_abc"}, path: "/contacts/cnt_abc", method: exchange.MethodGet, wantErr: nil},
		{name: "update contact", route: Route{UpdateContact, "cnt_abc"}, path: "/contacts/cnt_abc", method: exchange.MethodPatch, wantErr: nil},
		{name: "delete contact", route: Route{DeleteContact, "cnt_abc"}, path: "/contacts/cnt_abc", method: exchange.MethodDelete, wantErr: nil},
		{name: "create campaign", route: Route{Operation: CreateCampaign}, path: "/campaigns", method: exchange.MethodPost, wantErr: nil},
		{name: "list campaigns", route: Route{Operation: ListCampaigns}, path: "/campaigns", method: exchange.MethodGet, wantErr: nil},
		{name: "read campaign", route: Route{ReadCampaign, "campaign-1"}, path: "/campaigns/campaign-1", method: exchange.MethodGet, wantErr: nil},
		{name: "update campaign", route: Route{UpdateCampaign, "campaign-1"}, path: "/campaigns/campaign-1", method: exchange.MethodPatch, wantErr: nil},
		{name: "delete campaign", route: Route{DeleteCampaign, "campaign-1"}, path: "/campaigns/campaign-1", method: exchange.MethodDelete, wantErr: nil},
		{name: "send campaign", route: Route{SendCampaign, "campaign-1"}, path: "/campaigns/campaign-1/send", method: exchange.MethodPost, wantErr: nil},
		{name: "cancel campaign", route: Route{CancelCampaign, "campaign-1"}, path: "/campaigns/campaign-1/cancel", method: exchange.MethodPost, wantErr: nil},
		{name: "campaign statistics", route: Route{ReadCampaignStats, "campaign-1"}, path: "/campaigns/campaign-1/stats", method: exchange.MethodGet, wantErr: nil},
		{name: "campaign preview send", route: Route{TestCampaign, "campaign-1"}, path: "/campaigns/campaign-1/test", method: exchange.MethodPost, wantErr: nil},
		{name: "read template metadata", route: Route{ReadTemplate, "template-1"}, path: "/templates/template-1", method: exchange.MethodGet, wantErr: nil},
		{name: "absent operation", wantErr: core.ErrPlunkBinding},
		{name: "future operation", route: Route{Operation: 255}, wantErr: core.ErrPlunkBinding},
		{name: "missing resource", route: Route{Operation: SendCampaign}, wantErr: core.ErrPlunkBinding},
		{name: "unexpected resource", route: Route{SendEmail, "campaign-1"}, wantErr: core.ErrPlunkBinding},
		{name: "traversal resource", route: Route{SendCampaign, "../send"}, wantErr: core.ErrPlunkBinding},
		{name: "escaped delimiter", route: Route{ReadContact, "a%2fb"}, wantErr: core.ErrPlunkBinding},
		{name: "query injection", route: Route{ReadContact, "a?secret=b"}, wantErr: core.ErrPlunkBinding},
		{name: "fragment injection", route: Route{ReadCampaign, "a#b"}, wantErr: core.ErrPlunkBinding},
		{name: "unicode identity", route: Route{ReadCampaign, "你好"}, wantErr: core.ErrPlunkBinding},
		{name: "control identity", route: Route{ReadCampaign, "a\nb"}, wantErr: core.ErrPlunkBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target, e := tc.route.Endpoint()
			method, methodErr := tc.route.Method()
			if !errors.Is(e, tc.wantErr) || !errors.Is(methodErr, tc.wantErr) {
				t.Fatalf("route errors=%v,%v, want %v", e, methodErr, tc.wantErr)
			}
			if e != nil {
				if target != (core.HTTPEndpoint{}) || method != exchange.Method(0) {
					t.Fatalf("rejected route = (%v, %v), want zero endpoint and method", target, method)
				}
				return
			}
			got := target.HTTPURL()
			if got.Host != core.PlunkAPIHost || got.Path != tc.path || method != tc.method || !validOperationPath(got.Path, method) {
				t.Fatalf("route=%s,%v, want %s,%v", target.String(), method, tc.path, tc.method)
			}
		})
	}
}
func FuzzResourceRouteSemanticClosure(f *testing.F) {
	for op := SendEmail; op <= ReadTemplate; op++ {
		r := Route{Operation: op}
		switch op {
		case SendEmail, UpsertContact, ListContacts, CreateCampaign, ListCampaigns:
		default:
			r.ResourceID = "provider-1"
		}
		if r.Validate() != nil {
			f.Fatalf("nominal route Validate() = %v, want nil", r.Validate())
		}
		f.Add(uint8(op), r.ResourceID)
	}
	f.Add(uint8(SendCampaign), "../send")
	f.Fuzz(func(t *testing.T, op uint8, id string) {
		r := Route{Operation: Operation(op), ResourceID: id}
		endpoint, e := r.Endpoint()
		method, me := r.Method()
		if e != nil {
			if !errors.Is(e, core.ErrPlunkBinding) || !errors.Is(me, core.ErrPlunkBinding) || endpoint != (core.HTTPEndpoint{}) {
				t.Fatalf("refusal=%+v,%v,%v, want zero bound refusal", endpoint, e, me)
			}
			return
		}
		if r.Validate() != nil || me != nil || endpoint.Validate() != nil {
			t.Fatalf("admitted route=%+v,%v, want valid", r, me)
		}
		u := endpoint.HTTPURL()
		if u.Host != core.PlunkAPIHost || u.Scheme != core.SchemeHTTPS || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !validOperationPath(u.Path, method) {
			t.Fatalf("endpoint=%s, want single provider-bound operation", endpoint.String())
		}
		if id != "" && !strings.Contains(u.Path, "/"+id) {
			t.Fatalf("endpoint=%s, want exact resource %q", endpoint.String(), id)
		}
		again, e := r.Endpoint()
		if e != nil || again != endpoint {
			t.Fatalf("repeat=%+v,%v, want same nominal endpoint", again, e)
		}
	})
}

type resourceRedirect struct {
	target    *url.URL
	transport http.RoundTripper
}

func (r resourceRedirect) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	u := *req.URL
	u.Scheme = r.target.Scheme
	u.Host = r.target.Host
	copy.URL = &u
	return r.transport.RoundTrip(copy)
}
func TestResourceClientUsesExchangeAndSingleAttemptLayerTriad(t *testing.T) {
	t.Parallel()
	cases := []struct {
		wantErr   error
		route     Route
		name      string
		wantCalls int64
		method    exchange.Method
	}{
		{name: "create campaign reaches provider", route: Route{Operation: CreateCampaign}, method: exchange.MethodPost, wantCalls: 1, wantErr: nil},
		{name: "send campaign reaches provider", route: Route{SendCampaign, "campaign-1"}, method: exchange.MethodPost, wantCalls: 1, wantErr: nil},
		{name: "cancel campaign reaches provider", route: Route{CancelCampaign, "campaign-1"}, method: exchange.MethodPost, wantCalls: 1, wantErr: nil},
		{name: "contact patch reaches provider", route: Route{UpdateContact, "contact-1"}, method: exchange.MethodPatch, wantCalls: 1, wantErr: nil},
		{name: "contact delete reaches provider", route: Route{DeleteContact, "contact-1"}, method: exchange.MethodDelete, wantCalls: 1, wantErr: nil},
		{name: "read cannot cross write door", route: Route{ReadCampaign, "campaign-1"}, method: exchange.MethodGet, wantCalls: 0, wantErr: core.ErrPlunkBinding},
		{name: "wrong operation method emits no request", route: Route{SendCampaign, "campaign-1"}, method: exchange.MethodPatch, wantCalls: 0, wantErr: core.ErrPlunkBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int64
			wantKey := "resource-fixture"
			if tc.method == exchange.MethodDelete {
				wantKey = ""
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") != "Bearer sk_local_fixture" || r.Header.Get("Idempotency-Key") != wantKey || r.Method != tc.method.String() {
					t.Errorf("HTTP method/auth/key did not bind to request")
				}
				n, e := io.Copy(io.Discard, r.Body)
				if e != nil || n == 0 {
					t.Errorf("request body bytes/error=%d/%v, want nonempty body", n, e)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, "{}")
			}))
			defer server.Close()
			target, e := url.Parse(server.URL)
			if e != nil {
				t.Fatal(e)
			}
			httpClient, e := exchange.NewClient(&http.Client{Transport: resourceRedirect{target, server.Client().Transport}})
			if e != nil {
				t.Fatal(e)
			}
			credential, e := ParseCredential([]byte("sk_local_fixture"))
			if e != nil {
				t.Fatal(e)
			}
			defer func() {
				if err := credential.Close(); err != nil {
					t.Errorf("credential.Close() = %v, want nil", err)
				}
			}()
			client, e := NewClient(httpClient, credential)
			if e != nil {
				t.Fatal(e)
			}
			defer func() {
				if err := client.Close(); err != nil {
					t.Errorf("client.Close() = %v, want nil", err)
				}
			}()
			request := plunkIdempotencyRequest(t, "resource-fixture")
			request.Target, e = tc.route.Endpoint()
			if e != nil {
				t.Fatal(e)
			}
			request.Semantics.Method = tc.method
			if tc.method == exchange.MethodDelete {
				request.Semantics.Replay = exchange.ReplaySingleAttempt
				request.Semantics.IdempotencyKey = exchange.IdempotencyKey{}
			}
			_, gotErr := client.RoundTrip(t.Context(), Request{Stream: request}, plunkStreamPolicy(t))
			if !errors.Is(gotErr, tc.wantErr) || calls.Load() != tc.wantCalls {
				t.Fatalf("RoundTrip()=%v calls=%d, want %v/%d", gotErr, calls.Load(), tc.wantErr, tc.wantCalls)
			}
		})
	}
}
