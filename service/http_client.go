package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/logger"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/setting/system_setting"

	"golang.org/x/net/idna"
	"golang.org/x/net/proxy"
)

var (
	httpClient              *http.Client
	ssrfProtectedHTTPClient *http.Client
	proxyClients            = proxyHTTPClientCache{
		clients: make(map[string]*http.Client),
		aliases: make(map[string]string),
	}
	legacyProxyURLWarnings sync.Map
)

type proxyHTTPClientCache struct {
	mutex   sync.RWMutex
	clients map[string]*http.Client
	aliases map[string]string // rawProxyURL -> canonicalProxyURL
}

type proxyURLConfig struct {
	parsedURL *url.URL
	cacheKey  string
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if err := CheckRedirectTarget(req, via); err != nil {
		return err
	}
	return dropCredentialsLeavingOrigin(req, via)
}

// CheckRedirectTarget applies the relay client's redirect limits, the fetch setting's SSRF
// rules and a 10-hop bound, without its credential rule, for a client that applies its own.
func CheckRedirectTarget(req *http.Request, via []*http.Request) error {
	urlStr := req.URL.String()
	if err := validateURLWithCurrentFetchSetting(urlStr, true); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", common.MaskSensitiveInfo(urlStr), err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

func checkProtectedFetchRedirect(req *http.Request, via []*http.Request) error {
	urlStr := req.URL.String()
	if err := ValidateSSRFProtectedFetchURL(urlStr); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", common.MaskSensitiveInfo(urlStr), err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return dropCredentialsLeavingOrigin(req, via)
}

// redirectHeaders are the request headers a redirect to another origin keeps: they describe the
// request and its body and cannot carry a credential. Go drops only Authorization, Cookie and
// WWW-Authenticate on such a redirect, and only for another domain, while provider keys travel in
// headers such as X-Api-Key, Api-Key or X-Goog-Api-Key, and header overrides may name any header.
// Referer is not kept: Go sets it to the previous URL with its query, which may hold a key.
var redirectHeaders = map[string]struct{}{
	"Accept":           {},
	"Accept-Encoding":  {},
	"Accept-Language":  {},
	"Cache-Control":    {},
	"Content-Encoding": {},
	"Content-Language": {},
	"Content-Type":     {},
	"Pragma":           {},
	"User-Agent":       {},
}

// errRedirectBodyLeavingOrigin refuses a 307 or 308 redirect to another origin, which would send
// the request body there again.
var errRedirectBodyLeavingOrigin = errors.New("a redirect to another origin cannot resend the request body")

// dropCredentialsLeavingOrigin removes every header that may carry a credential from a redirected
// request whose scheme, host or port differs from the first request's, other than an upgrade of
// the same host to HTTPS (see isHTTPSUpgrade), so a provider or a
// redirect it is tricked into cannot send the channel's credentials to another server, or in
// clear text over HTTP. The headers were copied from the first request before CheckRedirect runs.
// It refuses such a redirect when it would resend the body, as a 307 or 308 does: the body holds
// the user's content and may hold credentials that parameter overrides write into it.
func dropCredentialsLeavingOrigin(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	origin := func(target *url.URL) string {
		scheme, port := strings.ToLower(target.Scheme), target.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443"}[scheme]
		}
		return scheme + "://" + net.JoinHostPort(strings.ToLower(target.Hostname()), port)
	}
	if origin(req.URL) == origin(via[0].URL) || isHTTPSUpgrade(via[0].URL, req.URL) {
		return nil
	}
	if req.Body != nil && req.Body != http.NoBody {
		return errRedirectBodyLeavingOrigin
	}
	for name := range req.Header {
		if _, ok := redirectHeaders[http.CanonicalHeaderKey(name)]; !ok {
			req.Header.Del(name)
		}
	}
	return nil
}

// isHTTPSUpgrade reports whether a redirect from one URL to target only upgrades it to HTTPS: the
// same host, from http to https, on the same explicit port or from the default HTTP port to the
// default HTTPS one. Servers often answer plain HTTP so, and the credentials then travel encrypted
// to the server they were meant for.
func isHTTPSUpgrade(from *url.URL, target *url.URL) bool {
	if !strings.EqualFold(from.Scheme, "http") || !strings.EqualFold(target.Scheme, "https") ||
		!strings.EqualFold(from.Hostname(), target.Hostname()) {
		return false
	}
	fromPort, targetPort := from.Port(), target.Port()
	return fromPort == targetPort || ((fromPort == "" || fromPort == "80") && (targetPort == "" || targetPort == "443"))
}

// errMetadataAddress refuses a channel connection to a cloud metadata service.
var errMetadataAddress = errors.New("connections to cloud metadata and link-local addresses are not allowed")

// metadataAddresses are metadata service addresses outside the link-local ranges: Alibaba Cloud's,
// in the shared address space that VPNs such as Tailscale also use, AWS's IPv6 one, and Azure's
// WireServer and host agent, which every Azure VM reaches.
var metadataAddresses = []netip.Addr{
	netip.MustParseAddr("100.100.100.200"), netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("168.63.129.16"),
}

// metadataHostNames name a metadata service. A proxy in that cloud resolves them even where the
// gateway cannot.
var metadataHostNames = []string{"metadata.google.internal", "metadata.goog"}

// nat64Prefix and nat64LocalPrefix embed IPv4 addresses in IPv6 ones a NAT64 gateway translates back.
var (
	nat64Prefix      = netip.MustParsePrefix("64:ff9b::/96")
	nat64LocalPrefix = netip.MustParsePrefix("64:ff9b:1::/48")
)

// isMetadataAddress reports whether ip is a link-local address, where cloud providers serve
// instance metadata and credentials, or another metadata address, also when written as an
// IPv4-mapped address or as an IPv6 address a NAT64 gateway translates to one. Within the
// local-use NAT64 prefix the operator chooses the prefix length, so the IPv4 address is read at
// each position RFC 6052 allows there: after a /48, /56, /64 or /96 prefix.
func isMetadataAddress(ip netip.Addr) bool {
	ip = ip.WithZone("").Unmap()
	candidates := []netip.Addr{ip}
	embedded := ip.As16()
	switch {
	case nat64Prefix.Contains(ip):
		candidates = append(candidates, netip.AddrFrom4([4]byte(embedded[12:])))
	case nat64LocalPrefix.Contains(ip):
		// Bits 64-71 are reserved by RFC 6052, so prefixes shorter than /96 skip byte 8.
		candidates = append(candidates,
			netip.AddrFrom4([4]byte{embedded[6], embedded[7], embedded[9], embedded[10]}),
			netip.AddrFrom4([4]byte{embedded[7], embedded[9], embedded[10], embedded[11]}),
			netip.AddrFrom4([4]byte(embedded[9:13])),
			netip.AddrFrom4([4]byte(embedded[12:])),
		)
	}
	return slices.ContainsFunc(candidates, func(candidate netip.Addr) bool {
		return candidate.IsLinkLocalUnicast() || candidate.IsLinkLocalMulticast() || slices.Contains(metadataAddresses, candidate)
	})
}

// refuseMetadataAddress is a dial Control function. It refuses a connection to a metadata
// address (see isMetadataAddress). It sees the address being connected after any name
// resolution, so no spelling of a base URL and no DNS answer, including one that changes after an
// earlier check, reaches them directly. Through a proxy it sees only the proxy's address: the
// proxied target is checked by refuseProxiedMetadataTarget instead. Loopback and private
// addresses stay reachable for self-hosted providers.
func refuseMetadataAddress(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if isMetadataAddress(ip) {
		return fmt.Errorf("%w: %s", errMetadataAddress, ip.WithZone(""))
	}
	return nil
}

// proxyTargetLookups remembers which names the gateway resolves to a metadata address, so a
// request sent through a proxy waits for at most one lookup of its host a minute, also where the
// gateway cannot resolve the names its proxy can.
var proxyTargetLookups = &metadataLookupCache{resolver: net.DefaultResolver, entries: make(map[string]metadataLookup)}

type metadataLookup struct {
	address netip.Addr // the metadata address the name resolved to, if any
	expires time.Time
}

type metadataLookupCache struct {
	resolver ssrfResolver
	mutex    sync.Mutex
	entries  map[string]metadataLookup
}

// resolvedMetadataAddress returns the metadata address host resolves to, or the zero Addr when it
// resolves to none or cannot be resolved.
func (cache *metadataLookupCache) resolvedMetadataAddress(ctx context.Context, host string) netip.Addr {
	now := time.Now()
	cache.mutex.Lock()
	entry, ok := cache.entries[host]
	cache.mutex.Unlock()
	if ok && now.Before(entry.expires) {
		return entry.address
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	addresses, err := cache.resolver.LookupIPAddr(lookupCtx, host)
	cancel()
	if err != nil && ctx.Err() != nil {
		return netip.Addr{}
	}
	entry = metadataLookup{expires: now.Add(time.Minute)}
	for _, address := range addresses {
		if ip, ok := netip.AddrFromSlice(address.IP); ok && isMetadataAddress(ip) {
			entry.address = ip.Unmap()
			break
		}
	}
	cache.mutex.Lock()
	if len(cache.entries) >= 4096 {
		clear(cache.entries)
	}
	cache.entries[host] = entry
	cache.mutex.Unlock()
	return entry.address
}

// refuseProxiedMetadataTarget refuses a channel request target that a proxy, not the gateway,
// connects to: a metadata address in any notation a proxy may accept, a metadata host name, or a
// name the gateway resolves to a metadata address. The proxy may resolve a name differently, so
// operators should still deny these destinations on the proxy; a name the gateway cannot resolve
// is left to it.
func refuseProxiedMetadataTarget(ctx context.Context, host string) error {
	// Go sends a non-ASCII host to the proxy in its IDNA mapping, which turns fullwidth digits,
	// letters and dots into ASCII ones, so the mapped host is the one to check.
	if strings.ContainsFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) {
		if mapped, err := idna.Lookup.ToASCII(host); err == nil {
			host = mapped
		}
	}
	host = strings.TrimRight(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if isMetadataAddress(ip) {
			return fmt.Errorf("%w: %s", errMetadataAddress, host)
		}
		return nil
	}
	// Proxies that parse hosts with inet_aton also read 2852039166, 0xa9fea9fe or 169.254.43518
	// as 169.254.169.254: up to four numbers, the last filling the remaining bytes.
	if parts := strings.Split(host, "."); len(parts) <= 4 {
		var value uint64
		numeric := true
		for i, part := range parts {
			bits := 8
			if i == len(parts)-1 {
				bits = 8 * (5 - len(parts))
			}
			number, err := strconv.ParseUint(part, 0, 32)
			if err != nil || number >= 1<<bits {
				numeric = false
				break
			}
			value = value<<bits | number
		}
		if numeric && isMetadataAddress(netip.AddrFrom4([4]byte{byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)})) {
			return fmt.Errorf("%w: %s", errMetadataAddress, host)
		}
	}
	if slices.Contains(metadataHostNames, host) {
		return fmt.Errorf("%w: %s", errMetadataAddress, host)
	}
	if address := proxyTargetLookups.resolvedMetadataAddress(ctx, host); address.IsValid() {
		return fmt.Errorf("%w: %s resolves to %s", errMetadataAddress, host, address)
	}
	return nil
}

// GuardChannelProxy wraps the proxy selector of a channel client, such as http.ProxyFromEnvironment
// or a channel's proxy setting, so that a request it sends through a proxy is refused when the
// target is a metadata address (see refuseProxiedMetadataTarget). A request it sends directly is
// checked by the dialer's refuseMetadataAddress. A plain-HTTP request names its Host, which a
// header override may set, as the target in the request line it sends to an HTTP proxy, so that
// host is checked as well.
func GuardChannelProxy(selectProxy func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	if selectProxy == nil {
		return nil
	}
	return func(req *http.Request) (*url.URL, error) {
		proxyURL, err := selectProxy(req)
		if err != nil || proxyURL == nil {
			return proxyURL, err
		}
		if err := refuseProxiedMetadataTarget(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
		if req.Host != "" && req.Host != req.URL.Host {
			hostHeader := &url.URL{Host: req.Host}
			if err := refuseProxiedMetadataTarget(req.Context(), hostHeader.Hostname()); err != nil {
				return nil, err
			}
		}
		return proxyURL, nil
	}
}

// newChannelDialer returns the dialer for connections to channel upstreams and proxies.
func newChannelDialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   refuseMetadataAddress,
	}
}

// channelTransport is the transport of ChannelTransport, made once.
var channelTransport = sync.OnceValue(func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = GuardChannelProxy(http.ProxyFromEnvironment)
	transport.DialContext = newChannelDialer().DialContext
	return transport
})

// ChannelTransport returns a transport like http.DefaultTransport that dials as channel
// connections do, for channel management requests that do not use the relay client.
func ChannelTransport() http.RoundTripper {
	return channelTransport()
}

// ChannelDialContext dials a channel upstream or proxy as the relay HTTP client does, for clients
// such as WebSocket dialers that make their own connections.
func ChannelDialContext(ctx context.Context, network string, address string) (net.Conn, error) {
	return newChannelDialer().DialContext(ctx, network, address)
}

func validateURLWithCurrentFetchSetting(urlStr string, applyDomainIPFilter bool) error {
	fetchSetting := system_setting.GetFetchSetting()
	return common.ValidateURLWithFetchSetting(urlStr, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, applyDomainIPFilter && fetchSetting.ApplyIPFilterForDomain)
}

func ValidateSSRFProtectedFetchURL(urlStr string) error {
	return validateURLWithCurrentFetchSetting(urlStr, true)
}

// maxTimeoutSeconds is the largest number of seconds that still converts to a
// time.Duration without overflowing (~292 years).
const maxTimeoutSeconds = int(math.MaxInt64 / int64(time.Second))

func newRelayHTTPTransport() *http.Transport {
	var transport *http.Transport
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok && defaultTransport != nil {
		transport = defaultTransport.Clone()
	} else {
		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		transport = &http.Transport{
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		}
	}
	transport.Proxy = GuardChannelProxy(http.ProxyFromEnvironment)
	transport.DialContext = newChannelDialer().DialContext
	transport.MaxIdleConns = common.RelayMaxIdleConns
	transport.MaxIdleConnsPerHost = common.RelayMaxIdleConnsPerHost
	transport.IdleConnTimeout = time.Duration(common.RelayIdleConnTimeout) * time.Second
	if seconds := common.RelayHTTP2PingIdleTimeout; seconds > 0 {
		if transport.HTTP2 == nil {
			transport.HTTP2 = &http.HTTP2Config{}
		}
		// Probe the upstream connection, independently of downstream SSE heartbeats.
		transport.HTTP2.SendPingTimeout = time.Duration(min(seconds, maxTimeoutSeconds)) * time.Second
		transport.HTTP2.PingTimeout = time.Duration(min(max(common.RelayHTTP2PingTimeout, 0), maxTimeoutSeconds)) * time.Second
	}
	// Bound the wait for upstream response headers. Without it, an upstream that
	// accepts the connection but never responds (and never sends FIN/RST) parks the
	// goroutine forever, and every buffer that request owns -- the raw body read by
	// io.ReadAll, the decoded messages, and the re-marshalled upstream body -- stays
	// reachable for the lifetime of the process.
	//
	// This only covers the wait for the headers; streaming after the headers arrive
	// is not affected. Set RELAY_RESPONSE_HEADER_TIMEOUT=0 to restore the old
	// unbounded behaviour.
	if seconds := common.RelayResponseHeaderTimeout; seconds > 0 {
		// Clamp before converting: seconds beyond maxTimeoutSeconds overflow
		// time.Duration and can wrap into a tiny positive timeout, which would cut
		// every relay request instead of only the stuck ones.
		if seconds > maxTimeoutSeconds {
			seconds = maxTimeoutSeconds
		}
		transport.ResponseHeaderTimeout = time.Duration(seconds) * time.Second
	}
	transport.ForceAttemptHTTP2 = true
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig.Clone()
	}
	return transport
}

func newRelayHTTPClient(transport http.RoundTripper) *http.Client {
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: checkRedirect,
	}
	if common.RelayTimeout != 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}
	return client
}

func clientCacheKey(proxyCacheKey string, policy HTTPTransportPolicy) string {
	return proxyCacheKey + "\x00" + policy.cacheKeyPart()
}

func InitHttpClient() {
	policy := defaultHTTPTransportPolicy()
	httpClient = newDirectHTTPClient(policy, nil)
	proxyClients.store(clientCacheKey("", policy), httpClient)
	ssrfProtectedHTTPClient = newProtectedFetchHTTPClient()
}

// GetHttpClient returns the general outbound client used by relay/provider
// integrations. Do not attach the SSRF-protected dialer here: provider base URLs
// are root/operator-managed deployment targets, not arbitrary user-controlled
// input, and may legitimately point at private networks, private-link endpoints,
// self-hosted services, or local proxies. Code paths that fetch arbitrary
// user-controlled URLs must use GetSSRFProtectedHTTPClient or
// ValidateSSRFProtectedFetchURL instead.
func GetHttpClient() *http.Client {
	return httpClient
}

// GetSSRFProtectedHTTPClient returns a client that checks for SSRF at dial time.
// InitHttpClient initializes ssrfProtectedHTTPClient at startup; it is read-only thereafter.
func GetSSRFProtectedHTTPClient() *http.Client {
	if fetchSetting := system_setting.GetFetchSetting(); fetchSetting != nil && !fetchSetting.EnableSSRFProtection {
		return GetHttpClient()
	}
	return ssrfProtectedHTTPClient
}

// GetUpstreamMediaHTTPClient returns the client for a media URL that an upstream reported, such
// as a Midjourney image or a task artifact. The operator did not choose that URL. With SSRF
// protection on it is fetched with the protected client, which checks the address it actually
// connects to (or uses PROTECTED_FETCH_PROXY), and never through the channel proxy: the proxy
// resolves the hostname again, so a rebinding name checked here as public could reach an
// address only the proxy can see. With protection off the channel proxy applies as before.
func GetUpstreamMediaHTTPClient(rawProxyURL string, settings dto.ChannelSettings) (*http.Client, error) {
	fetchSetting := system_setting.GetFetchSetting()
	if strings.TrimSpace(rawProxyURL) == "" || fetchSetting == nil || fetchSetting.EnableSSRFProtection {
		return GetSSRFProtectedHTTPClient(), nil
	}
	return GetHttpClientWithProxySettings(rawProxyURL, settings)
}

func newProxyURLConfig(parsedURL *url.URL) *proxyURLConfig {
	return &proxyURLConfig{
		parsedURL: parsedURL,
		cacheKey:  parsedURL.String(),
	}
}

func warnLegacyProxyURLOnce(config *proxyURLConfig) {
	if _, loaded := legacyProxyURLWarnings.LoadOrStore(config.cacheKey, struct{}{}); loaded {
		return
	}
	logger.LogWarn(
		context.Background(),
		common.LogText(
			"legacy proxy URL suffix ignored at runtime: scheme=%s host=%s; update the channel proxy setting",
			config.parsedURL.Scheme,
			config.parsedURL.Host,
		),
	)
}

// NormalizeProxyURL validates a proxy URL using runtime-compatible rules and returns its canonical cache key.
func NormalizeProxyURL(rawProxyURL string) (string, error) {
	parsedURL, legacySuffixStripped, err := common.ParseProxyURLRuntime(rawProxyURL)
	if err != nil {
		return "", err
	}
	if parsedURL == nil {
		return "", nil
	}
	config := newProxyURLConfig(parsedURL)
	if legacySuffixStripped {
		warnLegacyProxyURLOnce(config)
	}
	return config.cacheKey, nil
}

func (cache *proxyHTTPClientCache) store(fullKey string, client *http.Client) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.clients[fullKey] = client
}

func (cache *proxyHTTPClientCache) resolveProxyKey(rawProxyURL string) string {
	if canonicalKey, ok := cache.aliases[rawProxyURL]; ok {
		return canonicalKey
	}
	return rawProxyURL
}

func (cache *proxyHTTPClientCache) get(rawProxyURL string, policy HTTPTransportPolicy) (*http.Client, bool) {
	cache.mutex.RLock()
	defer cache.mutex.RUnlock()
	proxyKey := cache.resolveProxyKey(rawProxyURL)
	client, ok := cache.clients[clientCacheKey(proxyKey, policy)]
	return client, ok
}

func (cache *proxyHTTPClientCache) getOrCreate(
	rawProxyURL string,
	config *proxyURLConfig,
	policy HTTPTransportPolicy,
	factory func() (*http.Client, error),
) (*http.Client, error) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	proxyKey := ""
	if config != nil {
		proxyKey = config.cacheKey
		cache.aliases[rawProxyURL] = proxyKey
	} else if rawProxyURL != "" {
		proxyKey = cache.resolveProxyKey(rawProxyURL)
	}
	fullKey := clientCacheKey(proxyKey, policy)
	if client, ok := cache.clients[fullKey]; ok {
		return client, nil
	}

	client, err := factory()
	if err != nil {
		return nil, err
	}
	cache.clients[fullKey] = client
	return client, nil
}

func (cache *proxyHTTPClientCache) removeProxy(proxyCacheKey string) []*http.Client {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	removed := make([]*http.Client, 0)
	prefix := proxyCacheKey + "\x00"
	for key, client := range cache.clients {
		if strings.HasPrefix(key, prefix) {
			removed = append(removed, client)
			delete(cache.clients, key)
		}
	}
	for alias, canonicalKey := range cache.aliases {
		if canonicalKey == proxyCacheKey {
			delete(cache.aliases, alias)
		}
	}
	return removed
}

func (cache *proxyHTTPClientCache) reset() map[string]*http.Client {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	oldClients := cache.clients
	cache.clients = make(map[string]*http.Client)
	cache.aliases = make(map[string]string)
	return oldClients
}

func configureProxyTransport(transport *http.Transport, proxyURL *url.URL) error {
	switch proxyURL.Scheme {
	case "http", "https":
		transport.Proxy = GuardChannelProxy(http.ProxyURL(proxyURL))
		return nil
	case "socks5", "socks5h":
		transport.Proxy = nil
		dialer, err := proxy.FromURL(proxyURL, newChannelDialer())
		if err != nil {
			return err
		}
		contextDialer, ok := dialer.(proxy.ContextDialer)
		if !ok {
			return fmt.Errorf("SOCKS proxy dialer does not support context cancellation")
		}
		// The SOCKS proxy connects to the target, so check it before handing it over.
		transport.DialContext = func(ctx context.Context, network string, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if err := refuseProxiedMetadataTarget(ctx, host); err != nil {
				return nil, err
			}
			return contextDialer.DialContext(ctx, network, address)
		}
		return nil
	default:
		return fmt.Errorf("unsupported proxy scheme")
	}
}

func newTransportFactory(proxyURL *url.URL, tlsConfig *tls.Config) (func() *http.Transport, error) {
	// Validate proxy configuration once before creating shard transports.
	if proxyURL != nil {
		probe := newRelayHTTPTransport()
		if err := configureProxyTransport(probe, proxyURL); err != nil {
			return nil, err
		}
	}
	return func() *http.Transport {
		transport := newRelayHTTPTransport()
		if proxyURL != nil {
			_ = configureProxyTransport(transport, proxyURL)
		}
		if tlsConfig != nil {
			transport.TLSClientConfig = tlsConfig.Clone()
		}
		return transport
	}, nil
}

func newHTTPClientFromPolicy(policy HTTPTransportPolicy, proxyURL *url.URL, tlsConfig *tls.Config) (*http.Client, error) {
	if policy.TLSInsecureSkipVerify {
		tlsConfig = common.InsecureTLSConfig
	}
	factory, err := newTransportFactory(proxyURL, tlsConfig)
	if err != nil {
		return nil, err
	}
	return newHTTPClientFromTransportFactory(policy, factory), nil
}

func newHTTPClientFromTransportFactory(policy HTTPTransportPolicy, factory func() *http.Transport) *http.Client {
	if policy.Shards < 1 {
		policy.Shards = 1
	}
	if policy.Protocol == dto.HTTPProtocolHTTP1 || policy.Shards == 1 {
		transport := factory()
		applyHTTPTransportPolicy(transport, policy)
		return newRelayHTTPClient(transport)
	}
	shardedFactory := func() *http.Transport {
		transport := factory()
		applyHTTPTransportPolicy(transport, policy)
		return transport
	}
	return newRelayHTTPClient(newShardedRoundTripper(policy, shardedFactory))
}

func newDirectHTTPClient(policy HTTPTransportPolicy, tlsConfig *tls.Config) *http.Client {
	client, err := newHTTPClientFromPolicy(policy, nil, tlsConfig)
	if err != nil {
		// Direct clients cannot fail proxy configuration.
		transport := newRelayHTTPTransport()
		applyHTTPTransportPolicy(transport, policy)
		return newRelayHTTPClient(transport)
	}
	return client
}

// newHTTPClientWithPolicyAndTLS is a test seam that builds a never-used transport
// stack with the given policy and TLS config (for httptest certificate trust).
func newHTTPClientWithPolicyAndTLS(policy HTTPTransportPolicy, tlsConfig *tls.Config) *http.Client {
	return newDirectHTTPClient(policy, tlsConfig)
}

// GetHttpClientWithProxy returns the default client or a cached proxy-enabled client.
func GetHttpClientWithProxy(rawProxyURL string) (*http.Client, error) {
	return GetHttpClientWithProxySettings(rawProxyURL, dto.ChannelSettings{})
}

// GetHttpClientWithProxySettings returns a cached HTTP client for the proxy URL and
// channel transport settings. Default auto + 1 shard shares the same client pool as
// GetHttpClientWithProxy / GetHttpClient for the empty-proxy case.
func GetHttpClientWithProxySettings(rawProxyURL string, settings dto.ChannelSettings) (*http.Client, error) {
	policy := NormalizeHTTPTransportPolicy(settings)
	trimmedProxyURL := strings.TrimSpace(rawProxyURL)

	if trimmedProxyURL == "" {
		return getOrCreateDirectClient(policy)
	}

	if client, ok := proxyClients.get(trimmedProxyURL, policy); ok {
		return client, nil
	}

	parsedURL, legacySuffixStripped, err := common.ParseProxyURLRuntime(trimmedProxyURL)
	if err != nil {
		return nil, err
	}
	config := newProxyURLConfig(parsedURL)
	if legacySuffixStripped {
		warnLegacyProxyURLOnce(config)
	}
	return proxyClients.getOrCreate(trimmedProxyURL, config, policy, func() (*http.Client, error) {
		return newHTTPClientFromPolicy(policy, config.parsedURL, nil)
	})
}

func getOrCreateDirectClient(policy HTTPTransportPolicy) (*http.Client, error) {
	defaultPolicy := defaultHTTPTransportPolicy()
	if policy == defaultPolicy {
		if client := GetHttpClient(); client != nil {
			return client, nil
		}
		// Compatibility with pre-init callers: never assign httpClient outside InitHttpClient.
		return http.DefaultClient, nil
	}

	if client, ok := proxyClients.get("", policy); ok {
		return client, nil
	}
	return proxyClients.getOrCreate("", nil, policy, func() (*http.Client, error) {
		return newDirectHTTPClient(policy, nil), nil
	})
}

// InvalidateProxyClient removes every cached policy variant for one proxy and
// closes their idle connections (including all HTTP/2 shards).
func InvalidateProxyClient(rawProxyURL string) {
	parsedURL, legacySuffixStripped, err := common.ParseProxyURLRuntime(rawProxyURL)
	if err != nil || parsedURL == nil {
		return
	}
	config := newProxyURLConfig(parsedURL)
	if legacySuffixStripped {
		warnLegacyProxyURLOnce(config)
	}
	for _, client := range proxyClients.removeProxy(config.cacheKey) {
		client.CloseIdleConnections()
	}
}

// ResetProxyClientCache clears cached proxy and non-default direct policy clients
// and closes idle connections on every transport/shard. The package-level default
// httpClient pointer stays stable after InitHttpClient; it is only closed and
// re-registered in the policy cache so concurrent GetHttpClient readers never race
// a pointer replacement.
func ResetProxyClientCache() {
	defaultClient := httpClient
	for _, client := range proxyClients.reset() {
		client.CloseIdleConnections()
	}
	if defaultClient == nil {
		return
	}
	defaultClient.CloseIdleConnections()
	proxyClients.store(clientCacheKey("", defaultHTTPTransportPolicy()), defaultClient)
}
