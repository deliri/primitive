package twilio

import (
	"errors"
	"io"
	"maps"
	"net/url"
	"slices"

	"github.com/deliri/primitive/v2026/core"
)

// writeSortedWebhookForm writes the signed form content: every decoded name in
// byte order, each followed by its value. Go owns the form grammar and refuses
// an excessive field count. A repeated name has no single signed value.
func writeSortedWebhookForm(body []byte, destination io.Writer) error {
	fields, err := url.ParseQuery(string(body))
	if err != nil {
		return errors.Join(core.ErrTwilioBinding, err)
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		values := fields[name]
		if len(values) != 1 {
			return core.ErrTwilioBinding
		}
		if _, err := io.WriteString(destination, name); err != nil {
			return err
		}
		if _, err := io.WriteString(destination, values[0]); err != nil {
			return err
		}
	}
	return nil
}
