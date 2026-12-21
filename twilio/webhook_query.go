package twilio

import (
	"maps"
	"net/url"
	"slices"

	"github.com/deliri/primitive/v2026/core"
)

// parseWebhookQuery admits one query in Go's grammar and refuses the reserved
// digest name, which only Twilio may add.
func parseWebhookQuery(query string) (url.Values, error) {
	fields, err := url.ParseQuery(query)
	if err != nil {
		return nil, bindingError(err)
	}
	if fields.Has(core.TwilioWebhookBodySHA256QueryName) {
		return nil, core.ErrTwilioBinding
	}
	return fields, nil
}

// bindSignedWebhookQuery returns the body digest Twilio added to the observed
// query after proving that everything else is the configured query. Repeated
// values keep their arrival order within each decoded name.
func bindSignedWebhookQuery(configured, observed string) (core.SHA256Digest, error) {
	want, err := parseWebhookQuery(configured)
	if err != nil {
		return core.SHA256Digest{}, err
	}
	got, err := url.ParseQuery(observed)
	if err != nil {
		return core.SHA256Digest{}, bindingError(err)
	}
	encoded := got[core.TwilioWebhookBodySHA256QueryName]
	got.Del(core.TwilioWebhookBodySHA256QueryName)
	if len(encoded) != 1 || !maps.EqualFunc(want, got, slices.Equal[[]string]) {
		return core.SHA256Digest{}, core.ErrTwilioBinding
	}
	var digest core.SHA256Digest
	if err := digest.UnmarshalText([]byte(encoded[0])); err != nil {
		return core.SHA256Digest{}, bindingError(err)
	}
	return digest, nil
}
