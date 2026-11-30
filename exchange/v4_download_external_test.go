package exchange_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
	"github.com/deliri/primitive/v2026/temporal"
)

// v4Observed is what a SigV4 service would see for one GET.
type v4Observed struct {
	method, host, escapedPath, rawQuery string
	header                              http.Header
}

type v4Server struct {
	mutex    sync.Mutex
	requests []v4Observed
	server   *httptest.Server
}

func newV4Server(t testing.TB) *v4Server {
	t.Helper()
	s := &v4Server{}
	s.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mutex.Lock()
		s.requests = append(s.requests, v4Observed{method: r.Method, host: r.Host, escapedPath: r.URL.EscapedPath(), rawQuery: r.URL.RawQuery, header: r.Header.Clone()})
		s.mutex.Unlock()
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte("<ok/>"))
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *v4Server) taken() []v4Observed {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	out := s.requests
	s.requests = nil
	return out
}

// awsEscape is RFC 3986 unreserved-only escaping as the SigV4 specification
// requires for canonical query components.
func awsEscape(value string) string {
	var out strings.Builder
	for _, b := range []byte(value) {
		if b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || strings.IndexByte("-_.~", b) >= 0 {
			out.WriteByte(b)
			continue
		}
		out.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{b})))
	}
	return out.String()
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

// v4HeaderAuthorizationValid re-derives the SigV4 header signature from the
// request the server received, independently of the official signer.
func v4HeaderAuthorizationValid(observed v4Observed, access, secret, region, service string) bool {
	date := observed.header.Get("X-Amz-Date")
	payload := observed.header.Get("X-Amz-Content-Sha256")
	empty := sha256.Sum256(nil)
	if observed.method != http.MethodGet || len(date) != len("20260101T000000Z") || payload != hex.EncodeToString(empty[:]) {
		return false
	}
	scope := date[:8] + "/" + region + "/" + service + "/aws4_request"
	authorization := observed.header.Get("Authorization")
	prefix := "AWS4-HMAC-SHA256 Credential=" + access + "/" + scope + ", SignedHeaders="
	names, ok := strings.CutPrefix(authorization, prefix)
	if !ok {
		return false
	}
	split := strings.LastIndex(names, ", Signature=")
	if split < 0 {
		return false
	}
	names, signature := names[:split], names[split+len(", Signature="):]
	signed := strings.Split(names, ";")
	if !slices.IsSorted(signed) || !slices.Contains(signed, "host") || !slices.Contains(signed, "x-amz-content-sha256") || !slices.Contains(signed, "x-amz-date") {
		return false
	}
	var headers strings.Builder
	for _, name := range signed {
		value := observed.header.Get(name)
		if name == "host" {
			value = observed.host
		}
		headers.WriteString(name + ":" + strings.Join(strings.Fields(value), " ") + "\n")
	}
	query, err := url.ParseQuery(observed.rawQuery)
	if err != nil {
		return false
	}
	var pairs []string
	for key, values := range query {
		for _, value := range values {
			pairs = append(pairs, awsEscape(key)+"="+awsEscape(value))
		}
	}
	slices.Sort(pairs)
	canonical := strings.Join([]string{http.MethodGet, observed.escapedPath, strings.Join(pairs, "&"), headers.String(), names, payload}, "\n")
	digest := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + date + "\n" + scope + "\n" + hex.EncodeToString(digest[:])
	key := hmacSHA256([]byte("AWS4"+secret), date[:8])
	for _, part := range []string{region, service, "aws4_request"} {
		key = hmacSHA256(key, part)
	}
	return hmac.Equal([]byte(signature), []byte(hex.EncodeToString(hmacSHA256(key, toSign))))
}

func v4Signing(t testing.TB, region, service string) exchange.V4DownloadSigning {
	t.Helper()
	stamp, err := temporal.InstantFromUnixSeconds(1795708800)
	if err != nil {
		t.Fatal(err)
	}
	return exchange.V4DownloadSigning{Region: region, Service: service, AccessKey: []byte("test-access"), SecretKey: []byte("test-secret"), SignedAt: stamp}
}

func v4Call(t testing.TB, s *v4Server, target core.HTTPEndpoint, destination *bytes.Buffer) exchange.DownloadCall {
	t.Helper()
	return exchange.DownloadCall{Context: t.Context(), Client: mustExchangeClient(t, s.server.Client()), Policy: singleAttemptStreamPolicy(t),
		Request: exchange.DownloadRequest{Target: target, Destination: destination, Semantics: exchange.RequestSemantics{Method: exchange.MethodGet, Replay: exchange.ReplaySingleAttempt},
			ExpectedStatus: core.HTTPStatusOK()}}
}

func TestDownloadV4SignsTheActualNativeGET(t *testing.T) {
	t.Parallel()
	s := newV4Server(t)
	var body bytes.Buffer
	target := mustEndpoint(t, s.server.URL+"/bids/list?list-type=2&prefix=addenda%2F2026&max-keys=1000")
	if _, err := exchange.DownloadV4(v4Call(t, s, target, &body), v4Signing(t, "auto", "s3")); err != nil || body.String() != "<ok/>" {
		t.Fatalf("DownloadV4() = %v body %q, want the signed response", err, body.String())
	}
	got := s.taken()
	if len(got) != 1 || !v4HeaderAuthorizationValid(got[0], "test-access", "test-secret", "auto", "s3") {
		t.Fatalf("received %d requests, want one with a valid SigV4 header signature", len(got))
	}
	// Counterexample: the verifier rejects the same request under another secret.
	if v4HeaderAuthorizationValid(got[0], "test-access", "other-secret", "auto", "s3") {
		t.Fatal("verifier accepted a signature under the wrong secret")
	}
	for name, mutate := range map[string]func(*exchange.DownloadCall, *exchange.V4DownloadSigning){
		"redirect follow": func(c *exchange.DownloadCall, _ *exchange.V4DownloadSigning) {
			c.Policy.Redirect.Mode = exchange.RedirectSameOrigin
		},
		"POST": func(c *exchange.DownloadCall, _ *exchange.V4DownloadSigning) {
			c.Request.Semantics.Method = exchange.MethodPost
		},
		"secret header": func(c *exchange.DownloadCall, _ *exchange.V4DownloadSigning) {
			c.Request.SecretHeaders = []exchange.SecretHeader{{}}
		},
		"empty region":     func(_ *exchange.DownloadCall, s *exchange.V4DownloadSigning) { s.Region = "" },
		"slash in service": func(_ *exchange.DownloadCall, s *exchange.V4DownloadSigning) { s.Service = "s3/x" },
		"empty secret":     func(_ *exchange.DownloadCall, s *exchange.V4DownloadSigning) { s.SecretKey = nil },
		"plain HTTP": func(c *exchange.DownloadCall, _ *exchange.V4DownloadSigning) {
			c.Request.Target = mustEndpoint(t, "http://example.invalid/x")
		},
	} {
		call, signing := v4Call(t, s, target, &body), v4Signing(t, "auto", "s3")
		mutate(&call, &signing)
		if _, err := exchange.DownloadV4(call, signing); err == nil || len(s.taken()) != 0 {
			t.Fatalf("%s: DownloadV4() = %v, want refusal before any request", name, err)
		}
	}
}

// Fuzz the public door: every admitted request reaches the server exactly
// once with a signature an independent SigV4 verifier accepts; every refusal
// sends nothing.
func FuzzDownloadV4SignsExactRequest(f *testing.F) {
	s := newV4Server(f)
	f.Add("/bids/list", "prefix", "addenda/2026 v2", "auto", "s3")
	f.Add("/a%2Fb/~c", "max-keys", "1000", "us-east-1", "s3")
	f.Add("/", "", "", "", "s3")
	f.Add("/x", "k", "café & co", "région", "s3")
	f.Fuzz(func(t *testing.T, path, key, value, region, service string) {
		u, err := url.Parse(s.server.URL)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = path
		if key != "" {
			u.RawQuery = url.Values{key: {value}}.Encode()
		}
		target, err := core.ParseHTTPEndpoint(u.String())
		if err != nil {
			return
		}
		var body bytes.Buffer
		_, err = exchange.DownloadV4(v4Call(t, s, target, &body), v4Signing(t, region, service))
		got := s.taken()
		if err != nil {
			if len(got) != 0 {
				t.Fatalf("refused (%v) after sending %d requests", err, len(got))
			}
			return
		}
		if len(got) != 1 || body.String() != "<ok/>" || !v4HeaderAuthorizationValid(got[0], "test-access", "test-secret", region, service) {
			t.Fatalf("admitted %q?%q region %q service %q: %d requests, want one independently verified signature", path, u.RawQuery, region, service, len(got))
		}
	})
}
