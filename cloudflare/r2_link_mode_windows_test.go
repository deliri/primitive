package cloudflare

// privateLinkMode changes nothing: a Windows link carries no permission mode.
func privateLinkMode(string) error { return nil }
