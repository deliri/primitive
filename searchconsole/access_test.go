package searchconsole

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/googleidentity"
	"github.com/deliri/primitive/v2026/temporal"
)

const fixtureSigner = "search-reader@fixture-project.iam.gserviceaccount.com"
const fixtureSearchScope = "https://www.googleapis.com/auth/webmasters.readonly"

func TestSearchConsoleServiceAccountScopeBinding(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		status    int
		malformed bool
		wantErr   error
		wantRead  int32
	}{
		{name: "token-only reader uses one fixed read scope", status: http.StatusOK, wantRead: 1},
		{name: "denied token stops before Search Console", status: http.StatusForbidden, wantErr: core.ErrGoogleDelegationDenied},
		{name: "malformed token stops before Search Console", status: http.StatusOK, malformed: true, wantErr: core.ErrGoogleDelegationResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			now, err := temporal.Observe()
			if err != nil {
				t.Fatal(err)
			}
			start, err := now.Instant()
			if err != nil {
				t.Fatal(err)
			}
			duration, err := temporal.DurationFromSeconds(300)
			if err != nil {
				t.Fatal(err)
			}
			end, err := start.Add(duration)
			if err != nil {
				t.Fatal(err)
			}
			expiry, err := end.RFC3339Nano()
			if err != nil {
				t.Fatal(err)
			}
			if tc.malformed {
				expiry = "invalid"
			}

			var metadataCalls, iamCalls, readCalls atomic.Int32
			metadata := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				metadataCalls.Add(1)
				if r.Method != http.MethodGet || r.Host != "metadata.google.internal" ||
					r.URL.Path != "/computeMetadata/v1/instance/service-accounts/default/token" || r.Header.Get("Metadata-Flavor") != "Google" {
					t.Errorf("metadata call = %s %s, want attached service-account token", r.Method, r.URL)
				}
				w.Header().Set("Metadata-Flavor", "Google")
				writeJSON(t, w, 200, []byte(`{"access_token":"runtime-fixture","token_type":"Bearer","expires_in":3600}`))
			}))
			t.Cleanup(metadata.Close)
			network := providerNetwork(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Host {
				case "iamcredentials.googleapis.com":
					iamCalls.Add(1)
					var input struct {
						Scope    [1]string `json:"scope"`
						Lifetime string    `json:"lifetime"`
					}
					raw, err := io.ReadAll(io.LimitReader(r.Body, 1024))
					if r.Method != http.MethodPost ||
						r.URL.Path != "/v1/projects/-/serviceAccounts/"+fixtureSigner+":generateAccessToken" ||
						r.Header.Get("Authorization") != "Bearer runtime-fixture" ||
						err != nil || json.Unmarshal(raw, &input, json.RejectUnknownMembers(true)) != nil ||
						input.Scope != [1]string{fixtureSearchScope} || input.Lifetime != "300s" {
						t.Errorf("IAM request = %s %s, want one read-only access token for the configured reader", r.Method, r.URL)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if tc.status != http.StatusOK {
						writeJSON(t, w, tc.status, []byte(`{"error":{"message":"fixture IAM refusal"}}`))
						return
					}
					writeJSON(t, w, tc.status, fixtureJSON(t, struct {
						AccessToken string `json:"accessToken"`
						ExpireTime  string `json:"expireTime"`
					}{AccessToken: bearerFixture, ExpireTime: expiry}))
				case "www.googleapis.com":
					readCalls.Add(1)
					if r.Header.Get("Authorization") != "Bearer "+bearerFixture {
						t.Error("Search Console did not use the bearer from IAM")
					}
					writeJSON(t, w, 200, fixtureJSON(t, siteWire{Property: propertyFixture, Permission: "siteFullUser"}))
				default:
					t.Errorf("unexpected fixture host %q", r.Host)
					w.WriteHeader(http.StatusBadRequest)
				}
			}, metadata)

			reader, readerErr := googleidentity.ParseServiceAccountEmail(fixtureSigner)
			policy, policyErr := googleidentity.DefaultPolicy()
			if err := errors.Join(readerErr, policyErr); err != nil {
				t.Fatal(err)
			}
			source, err := NewServiceAccountSource(network, reader, policy)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = source.CloseIdleConnections() })
			client, err := NewClient(network, source)
			if err != nil {
				t.Fatal(err)
			}
			request := fixtureRequest(t)
			got, err := client.GetSite(t.Context(), SiteRequest{Property: request.Property, Policy: request.Policy})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("read error = %v, want %v", err, tc.wantErr)
			}
			want := Site{}
			if tc.wantErr == nil {
				want = Site{Property: request.Property, Permission: PermissionFull}
			}
			if got != want {
				t.Fatalf("site = %+v, want %+v", got, want)
			}
			if metadataCalls.Load() != 1 || iamCalls.Load() != 1 || readCalls.Load() != tc.wantRead {
				t.Fatalf("metadata/IAM/Sites calls = %d/%d/%d, want 1/1/%d", metadataCalls.Load(), iamCalls.Load(), readCalls.Load(), tc.wantRead)
			}
		})
	}
}
