# Writing a plugin

To use a plugin, see [Plugins](../README.md#plugins) in the README.

A plugin is an HTTP server that keeps nothing: the manager stores its settings
and sends them with each request. The types are in
[`internal/plugin`](../internal/plugin/plugin.go).

| Call | Receives | Answers |
| --- | --- | --- |
| `GET /plugin` | | `{protocol: 1, name, type: "sign-in", version, button, fields}` |
| `POST /check` | `{settings}` | `204`, or `422 {error}` |
| `POST /sign-in/start` | `{settings, redirectUrl, state}` | `{url, data}` |
| `POST /sign-in/finish` | `{settings, redirectUrl, query, data}` | `{email}` or `{failure: "provider" \| "email"}` |

Each entry in `fields` is `{key, label, kind, required}`, where `kind` is
`text`, `url` or `secret`. A saved secret is never shown again, and is dropped
if a `url` field changes. Only answer with an email address that you know
belongs to the person.
