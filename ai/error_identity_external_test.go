package ai_test

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/ai"
	"github.com/deliri/primitive/v2026/core"
)

func TestCredentialRefusalSelectsExactlyOneAIIdentity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		material []byte
		want     core.ErrorIdentity
		provider ai.Provider
	}{
		{name: "unknown provider", provider: ai.ProviderUnknown, material: []byte("key"), want: core.ErrAIContract},
		{name: "future provider", provider: 255, material: []byte("key"), want: core.ErrAIContract},
		{name: "unknown provider and absent key", provider: ai.ProviderUnknown, material: nil, want: core.ErrAIContract},
		{name: "OpenAI missing key", provider: ai.OpenAI, material: nil, want: core.ErrAIAuthentication},
		{name: "Anthropic missing key", provider: ai.Anthropic, material: nil, want: core.ErrAIAuthentication},
		{name: "OpenAI header injection", provider: ai.OpenAI, material: []byte("key\r\n"), want: core.ErrAIAuthentication},
		{name: "Anthropic header injection", provider: ai.Anthropic, material: []byte("key\r\n"), want: core.ErrAIAuthentication},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			credential, err := ai.ParseCredential(tc.provider, tc.material)
			if !errors.Is(err, tc.want) || credential.Validate() == nil {
				t.Fatalf("credential refusal = %v, want zero credential and %v", err, tc.want)
			}
			for _, identity := range [...]core.ErrorIdentity{core.ErrAIContract, core.ErrAIAuthentication, core.ErrAIBinding, core.ErrAIRateLimited, core.ErrAIUnavailable, core.ErrAIRequestRejected} {
				if errors.Is(err, identity) != (identity == tc.want) {
					t.Fatalf("credential refusal = %v also matched %v, want only %v", err, identity, tc.want)
				}
			}
		})
	}
}
