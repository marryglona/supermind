package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/setting/system_setting"
)

type ssrfResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

type protectedFetchDialer struct {
	resolver      ssrfResolver
	dialContext   func(ctx context.Context, network, address string) (net.Conn, error)
	getProtection func() (*common.SSRFProtection, bool, error)
}

type ssrfProtectedRoundTripper struct {
	resolver      ssrfResolver
	dialContext   func(ctx context.Context, network, address string) (net.Conn, error)
	getProtection func() (*common.SSRFProtection, bool, error)
	proxy         func(*http.Request) (*url.URL, error)

	mutex      sync.Mutex
	transports map[string]*http.Transport
}

func currentFetchProtection() (*common.SSRFProtection, bool, error) {
	fetchSetting := system_setting.GetFetchSetting()
	if !fetchSetting.EnableSSRFProtection {
		return nil, false, nil
	}

	protection, err := common.NewSSRFProtectionFromFetchSetting(
		fetchSetting.AllowPrivateIp,
		fetchSetting.DomainFilterMode,
		fetchSetting.IpFilterMode,
		fetchSetting.DomainList,
		fetchSetting.IpList,
		fetchSetting.AllowedPorts,
		fetchSetting.ApplyIPFilterForDomain,
	)
	if err != nil {
		return nil, true, err
	}
	return protection, true, nil
}

const (
	protectedFetchTLSHandshakeTimeout   = 15 * time.Second
	protectedFetchResponseHeaderTimeout = 60 * time.Second
)

// protectedFetchProxyEnv names the only proxy that protected fetches use.
//
// HTTP_PROXY / HTTPS_PROXY are deliberately ignored here. A forward proxy receives the target
// hostname and resolves it again, so the IP checks made on our own resolution would not bind
// the address the proxy connects to (DNS rebinding), and a proxy inside a private network can
// reach hosts the gateway itself is not meant to reach. Without this setting, protected fetches
// dial the resolved and validated IP directly.
//
// Trust boundary when PROTECTED_FETCH_PROXY is set: the URL and port (and, with IP filtering for
// domains on, the addresses we resolve) are still checked before the request is handed to the
// proxy, but the proxy resolves and connects on its own. Operators must point it at an egress
// proxy that enforces its own block of loopback, private, link-local and metadata destinations.
const protectedFetchProxyEnv = "PROTECTED_FETCH_PROXY"

func newProtectedFetchHTTPClient() *http.Client {
	return newProtectedFetchHTTPClientWithProxy(nil, nil, nil, configuredProtectedFetchProxy())
}

// configuredProtectedFetchProxy returns the proxy selector for PROTECTED_FETCH_PROXY, or nil to
// dial validated targets directly.
func configuredProtectedFetchProxy() func(*http.Request) (*url.URL, error) {
	rawProxyURL := strings.TrimSpace(os.Getenv(protectedFetchProxyEnv))
	if rawProxyURL == "" {
		for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
			if strings.TrimSpace(os.Getenv(name)) != "" {
				common.SysLog(common.LogText("%s is set but protected fetches (user media URLs, webhooks) dial targets directly; set %s to send them through an egress proxy", name, protectedFetchProxyEnv))
				break
			}
		}
		return nil
	}
	proxyURL, err := url.Parse(rawProxyURL)
	if err != nil || proxyURL.Host == "" {
		common.SysError(common.LogText("ignoring invalid %s; protected fetches dial targets directly", protectedFetchProxyEnv))
		return nil
	}
	switch proxyURL.Scheme {
	case "http", "https", "socks5", "socks5h":
		return http.ProxyURL(proxyURL)
	default:
		common.SysError(common.LogText("ignoring %s with unsupported scheme %q; protected fetches dial targets directly", protectedFetchProxyEnv, proxyURL.Scheme))
		return nil
	}
}

func newProtectedFetchHTTPClientWithDialer(resolver ssrfResolver, dialContext func(ctx context.Context, network, address string) (net.Conn, error), getProtection func() (*common.SSRFProtection, bool, error)) *http.Client {
	return newProtectedFetchHTTPClientWithProxy(resolver, dialContext, getProtection, nil)
}

func newProtectedFetchHTTPClientWithProxy(resolver ssrfResolver, dialContext func(ctx context.Context, network, address string) (net.Conn, error), getProtection func() (*common.SSRFProtection, bool, error), proxy func(*http.Request) (*url.URL, error)) *http.Client {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	if dialContext == nil {
		// Refuse metadata and link-local addresses at connect time, as channel connections do.
		// The fetch settings can let them through: AllowPrivateIp admits link-local literals, and
		// with IP filtering for domains off the dialer connects to whatever a hostname resolves to.
		netDialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
			Control:   refuseMetadataAddress,
		}
		dialContext = netDialer.DialContext
	}
	if getProtection == nil {
		getProtection = currentFetchProtection
	}

	client := &http.Client{
		Transport: &ssrfProtectedRoundTripper{
			resolver:      resolver,
			dialContext:   dialContext,
			getProtection: getProtection,
			proxy:         proxy,
			transports:    make(map[string]*http.Transport),
		},
		CheckRedirect: checkProtectedFetchRedirect,
	}
	if common.RelayTimeout != 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}
	return client
}

func (t *ssrfProtectedRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("invalid request")
	}
	if err := ValidateSSRFProtectedFetchURL(req.URL.String()); err != nil {
		return nil, err
	}

	var proxyURL *url.URL
	if t.proxy != nil {
		var err error
		proxyURL, err = t.proxy(req)
		if err != nil {
			return nil, err
		}
	}
	return t.transportFor(proxyURL).RoundTrip(req)
}

func (t *ssrfProtectedRoundTripper) CloseIdleConnections() {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	for _, transport := range t.transports {
		transport.CloseIdleConnections()
	}
}

func (t *ssrfProtectedRoundTripper) transportFor(proxyURL *url.URL) *http.Transport {
	// Cache by proxy address only. The proxy comes from PROTECTED_FETCH_PROXY, so the map stays bounded.
	// The target origin is user-controlled and must not be a cache key.
	key := "direct"
	if proxyURL != nil {
		key = proxyURL.String()
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if transport, ok := t.transports[key]; ok {
		return transport
	}

	transport := t.newTransport(proxyURL)
	t.transports[key] = transport
	return transport
}

func (t *ssrfProtectedRoundTripper) newTransport(proxyURL *url.URL) *http.Transport {
	dialContext := t.dialContext
	proxyFunc := http.ProxyURL(proxyURL)
	if proxyURL == nil {
		protectedDialer := &protectedFetchDialer{
			resolver:      t.resolver,
			dialContext:   t.dialContext,
			getProtection: t.getProtection,
		}
		dialContext = protectedDialer.DialContext
		proxyFunc = nil
	}

	// Targets are user-supplied URLs. Bound the handshake and the wait for
	// response headers so a server that accepts and never answers cannot pin
	// the request goroutine and connection, whatever RELAY_TIMEOUT is.
	transport := &http.Transport{
		MaxIdleConns:          common.RelayMaxIdleConns,
		MaxIdleConnsPerHost:   common.RelayMaxIdleConnsPerHost,
		IdleConnTimeout:       time.Duration(common.RelayIdleConnTimeout) * time.Second,
		ForceAttemptHTTP2:     true,
		Proxy:                 proxyFunc,
		DialContext:           dialContext,
		TLSHandshakeTimeout:   protectedFetchTLSHandshakeTimeout,
		ResponseHeaderTimeout: protectedFetchResponseHeaderTimeout,
	}
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig.Clone()
	}
	return transport
}

func (d *protectedFetchDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	protection, enabled, err := d.getProtection()
	if err != nil {
		return nil, err
	}
	if !enabled {
		return d.dialContext(ctx, network, addr)
	}

	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid dial address %s: %w", addr, err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, fmt.Errorf("invalid port: %s", portText)
	}
	if err := protection.ValidateNetworkTarget(host, port); err != nil {
		return nil, err
	}

	if ip := net.ParseIP(host); ip != nil {
		return d.dialContext(ctx, network, net.JoinHostPort(ip.String(), portText))
	}
	if !protection.ApplyIPFilterForDomain {
		return d.dialContext(ctx, network, addr)
	}

	resolved, err := d.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("DNS resolution failed for %s: %v", host, err)
	}

	var candidateIPs []net.IP
	for _, ipAddr := range resolved {
		ip := ipAddr.IP
		if ip == nil || !networkAllowsIP(network, ip) {
			continue
		}
		if err := protection.ValidateResolvedIP(host, ip); err != nil {
			return nil, err
		}
		candidateIPs = append(candidateIPs, ip)
	}

	var lastDialErr error
	for _, ip := range candidateIPs {
		conn, err := d.dialContext(ctx, network, net.JoinHostPort(ip.String(), portText))
		if err == nil {
			return conn, nil
		}
		lastDialErr = err
	}

	if lastDialErr != nil {
		return nil, lastDialErr
	}
	return nil, fmt.Errorf("DNS resolution for %s returned no usable IP addresses", host)
}

func networkAllowsIP(network string, ip net.IP) bool {
	switch network {
	case "tcp4":
		return ip.To4() != nil
	case "tcp6":
		return ip.To4() == nil
	default:
		return true
	}
}
