// Package mcpserver answers Model Context Protocol requests for a server that
// offers tools over the Streamable HTTP transport. It admits one POST body and
// its mirrored headers, answers discovery, tool listing and every protocol
// refusal itself, and calls the application only to run one named tool.
//
// It serves revision 2026-07-28, where each request carries its own protocol
// version and no session exists, and the 2025-06-18 and 2025-11-25 revisions
// that open with an initialize request. It keeps no state between requests in
// either case: every reply is derived from the request and the Server value.
//
// The caller owns reading the HTTP request within its own byte budget,
// authentication, the Origin check, the tools and what they mean, and writing
// the reply. The package issues no server-to-client requests, streams no
// events and implements no resources, prompts, subscriptions or tasks.
// Source: https://modelcontextprotocol.io/specification/2026-07-28
package mcpserver
