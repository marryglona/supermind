# Additional channel settings

Configure these channel settings in a JSON object:

- `force_format` (boolean): Set to `true` to force the data into OpenAI format.
- `proxy` (string): The network proxy URL. Supported schemes are `http`, `https`, `socks5` and `socks5h`. When saving a channel, include a scheme and host. The path must be empty or `/`; queries and fragments are not allowed. SOCKS proxies default to port `1080` at runtime if no port is specified.
- `thinking_to_content` (boolean): Set to `true` to wrap `reasoning_content` in `<think>` tags and include it in the returned content.

## JSON example

This configuration enables both conversions and uses a SOCKS proxy:

```json
{
    "force_format": true,
    "thinking_to_content": true,
    "proxy": "socks5://proxy.example:1080"
}
```

## Upgrade compatibility

Older versions ignored paths, queries and fragments in proxy URLs. To keep existing channels working after an upgrade, the runtime strips these suffixes and logs a warning once per proxy address per process. The warning omits credentials and the suffix. This does not change the database; correct the proxy URL before saving the channel again.

Proxy connections use a 30-second TCP dial timeout, a 30-second keepalive interval and a 10-second TLS handshake timeout. These timeouts also apply to relay requests without a channel proxy.
