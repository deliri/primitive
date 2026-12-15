package mcpserver

const (
	version20250618Text = "2025-06-18"
	version20251125Text = "2025-11-25"
	version20260728Text = "2026-07-28"
)

// version is one protocol revision served here. The first two open with an
// initialize request; the last carries its version on every request.
type version uint8

const (
	versionUnknown version = iota
	version20250618
	version20251125
	version20260728
	versionLimit
)

func versionTexts() [versionLimit]string {
	return [versionLimit]string{"", version20250618Text, version20251125Text, version20260728Text}
}

func (v version) text() string {
	if v >= versionLimit {
		return ""
	}
	return versionTexts()[v]
}

// handshake reports whether v is a revision that opens with initialize.
func (v version) handshake() bool {
	return v == version20250618 || v == version20251125
}

// parseVersion returns versionUnknown for any text that is not exactly one
// served revision.
func parseVersion(text string) version {
	if text == "" {
		return versionUnknown
	}
	for candidate, served := range versionTexts() {
		if served == text {
			return version(candidate)
		}
	}
	return versionUnknown
}

// supportedVersionTexts lists every served revision, newest first, as the
// discovery result and the unsupported-version refusal publish it.
func supportedVersionTexts() []string {
	return []string{version20260728Text, version20251125Text, version20250618Text}
}
