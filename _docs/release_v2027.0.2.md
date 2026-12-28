# Primitive v2027.0.2

Requests to Claude name API version `2026-10-21`. The import path stays
`github.com/deliri/primitive/v2027`.

## Upgrade

- Remove `temperature`, `top_p` and `top_k` from every Claude request. The new
  version answers 400 for them on every model, at any value.
- Put `document` blocks in `user` messages only, and drop `citations` from
  `text` blocks sent in `user` messages. The new version answers 400 for both.
- `ai.Anthropic20230601` is now `ai.Anthropic20261021`. The zero value selects it.
- Reply shapes of the Messages API are unchanged.

Source: https://platform.claude.com/docs/en/api/migration-2026-10-21
