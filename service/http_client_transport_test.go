package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

func withRelayHTTPTransportSettings(t *testing.T) {
	t.Helper()
	prevMaxIdle := common.RelayMaxIdleConns
	prevPerHost := common.RelayMaxIdleConnsPerHost
	prevTimeout := common.RelayIdleConnTimeout
	prevPingIdle, prevPingTimeout := common.RelayHTTP2PingIdleTimeout, common.RelayHTTP2PingTimeout
	common.RelayMaxIdleConns = 500
	common.RelayMaxIdleConnsPerHost = 100
	common.RelayIdleConnTimeout = 90
	common.RelayHTTP2PingIdleTimeout, common.RelayHTTP2PingTimeout = 1, 1
	t.Cleanup(func() {
		common.RelayMaxIdleConns = prevMaxIdle
		common.RelayMaxIdleConnsPerHost = prevPerHost
		common.RelayIdleConnTimeout = prevTimeout
		common.RelayHTTP2PingIdleTimeout, common.RelayHTTP2PingTimeout = prevPingIdle, prevPingTimeout
	})
}

func initDefaultHTTPClientFixture(t *testing.T) *http.Client {
	t.Helper()
	withRelayHTTPTransportSettings(t)
	if httpClient == nil {
		InitHttpClient()
	} else {
		ResetProxyClientCache()
	}
	require.NotNil(t, httpClient)
	t.Cleanup(ResetProxyClientCache)
	return httpClient
}

func TestShardedRoundTripperPerOriginRotation(t *testing.T) {
	s := &shardedRoundTripper{n: 4}
	originA := "https://a.example:443"
	originB := "https://b.example:443"

	gotA := make([]uint32, 0, 8)
	for range 8 {
		gotA = append(gotA, s.pickShard(originA))
	}
	assert.Equal(t, []uint32{0, 1, 2, 3, 0, 1, 2, 3}, gotA)

	gotB := make([]uint32, 0, 4)
	for range 4 {
		gotB = append(gotB, s.pickShard(originB))
	}
	assert.Equal(t, []uint32{0, 1, 2, 3}, gotB, "independent origins must have independent counters")

	var wg sync.WaitGroup
	const workers = 32
	const perWorker = 50
	var badShardCount atomic.Uint32
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for range perWorker {
				idx := s.pickShard(originA)
				if idx >= 4 {
					badShardCount.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, uint32(0), badShardCount.Load())
}

func TestOriginKeyUsesSchemeAndHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "HTTPS://Example.COM:8443/path", nil)
	assert.Equal(t, "https://Example.COM:8443", originKey(req))
}

func testTLSClientConfig(t *testing.T, server *httptest.Server) *tls.Config {
	t.Helper()
	pool := x509.NewCertPool()
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	require.True(t, pool.AppendCertsFromPEM(certPEM))
	return &tls.Config{RootCAs: pool}
}

func startHTTP2TLSServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func drainClose(t *testing.T, resp *http.Response) {
	t.Helper()
	require.NotNil(t, resp)
	_, err := io.Copy(io.Discard, resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

func TestAutoOneShardNegotiatesHTTP2SingleConnection(t *testing.T) {
	withRelayHTTPTransportSettings(t)

	var mu sync.Mutex
	addrs := make(map[string]struct{})
	var sawHTTP2 atomic.Bool

	server := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		addrs[r.RemoteAddr] = struct{}{}
		mu.Unlock()
		if r.ProtoMajor == 2 {
			sawHTTP2.Store(true)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	client := newHTTPClientWithPolicyAndTLS(defaultHTTPTransportPolicy(), testTLSClientConfig(t, server))
	for range 4 {
		resp, err := client.Get(server.URL)
		require.NoError(t, err)
		assert.Equal(t, 2, resp.ProtoMajor)
		drainClose(t, resp)
	}

	mu.Lock()
	defer mu.Unlock()
	assert.True(t, sawHTTP2.Load())
	assert.Len(t, addrs, 1, "auto+1 must reuse a single HTTP/2 connection")
}

func TestFourShardHTTP2ReusesExactlyFourConnections(t *testing.T) {
	withRelayHTTPTransportSettings(t)

	var mu sync.Mutex
	addrs := make(map[string]struct{})
	var nonHTTP2Count atomic.Uint32

	server := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		addrs[r.RemoteAddr] = struct{}{}
		mu.Unlock()
		if r.ProtoMajor != 2 {
			nonHTTP2Count.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	policy := HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 4}
	client := newHTTPClientWithPolicyAndTLS(policy, testTLSClientConfig(t, server))
	for range 8 {
		resp, err := client.Get(server.URL)
		require.NoError(t, err)
		assert.Equal(t, 2, resp.ProtoMajor)
		drainClose(t, resp)
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, uint32(0), nonHTTP2Count.Load())
	assert.Len(t, addrs, 4, "four shards must establish and reuse exactly four connections")
}

func TestForcedHTTP1AgainstHTTP2Server(t *testing.T) {
	withRelayHTTPTransportSettings(t)

	var nonHTTP1Count atomic.Uint32
	server := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 {
			nonHTTP1Count.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	policy := HTTPTransportPolicy{Protocol: dto.HTTPProtocolHTTP1, Shards: 1}
	client := newHTTPClientWithPolicyAndTLS(policy, testTLSClientConfig(t, server))
	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	assert.Equal(t, 1, resp.ProtoMajor)
	drainClose(t, resp)
	assert.Equal(t, uint32(0), nonHTTP1Count.Load())

	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	assert.False(t, transport.DisableKeepAlives)
	assert.False(t, transport.ForceAttemptHTTP2)
	assert.NotNil(t, transport.TLSNextProto)
	assert.Len(t, transport.TLSNextProto, 0)
}

func TestForcedHTTP1ConcurrentDistinctConnections(t *testing.T) {
	withRelayHTTPTransportSettings(t)

	const k = 8
	var mu sync.Mutex
	addrs := make(map[string]struct{})
	arrived := make(chan struct{}, k)
	release := make(chan struct{})
	var nonHTTP1Count atomic.Uint32

	server := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		addrs[r.RemoteAddr] = struct{}{}
		mu.Unlock()
		if r.ProtoMajor != 1 {
			nonHTTP1Count.Add(1)
		}
		arrived <- struct{}{}
		<-release
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	policy := HTTPTransportPolicy{Protocol: dto.HTTPProtocolHTTP1, Shards: 1}
	client := newHTTPClientWithPolicyAndTLS(policy, testTLSClientConfig(t, server))

	errCh := make(chan error, k)
	for range k {
		go func() {
			resp, err := client.Get(server.URL)
			if err != nil {
				errCh <- err
				return
			}
			if resp.ProtoMajor != 1 {
				errCh <- fmt.Errorf("expected HTTP/1.x, got %s", resp.Proto)
				_ = resp.Body.Close()
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			errCh <- nil
		}()
	}

	for range k {
		<-arrived
	}
	mu.Lock()
	activeAddrs := len(addrs)
	mu.Unlock()
	close(release)

	for range k {
		require.NoError(t, <-errCh)
	}
	assert.Equal(t, uint32(0), nonHTTP1Count.Load())
	assert.Equal(t, k, activeAddrs, "all HTTP/1.1 handlers active together must use K distinct connections")
}

func TestHTTPClientCachePolicyAndCompatibility(t *testing.T) {
	defaultClient := initDefaultHTTPClientFixture(t)

	compat, err := GetHttpClientWithProxy("")
	require.NoError(t, err)
	aware, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	assert.Same(t, defaultClient, compat)
	assert.Same(t, compat, aware)
	assert.Same(t, GetHttpClient(), aware)

	http1, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	assert.NotSame(t, aware, http1)

	sharded, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTP2ConnectionShards: 4})
	require.NoError(t, err)
	assert.NotSame(t, aware, sharded)
	assert.NotSame(t, http1, sharded)

	proxyA := "http://proxy.example:8080"
	proxyAlias := "http://proxy.example:8080/"
	clientA, err := GetHttpClientWithProxy(proxyA)
	require.NoError(t, err)
	clientAlias, err := GetHttpClientWithProxy(proxyAlias)
	require.NoError(t, err)
	assert.Same(t, clientA, clientAlias, "canonical proxy aliases must share the default policy client")

	proxyHTTP1, err := GetHttpClientWithProxySettings(proxyA, dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	assert.NotSame(t, clientA, proxyHTTP1)

	insecure, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.NotSame(t, aware, insecure, "skip-verify channels must not share the verifying client")
	insecureHTTP1, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1, TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.NotSame(t, http1, insecureHTTP1)
	proxyInsecure, err := GetHttpClientWithProxySettings(proxyA, dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.NotSame(t, clientA, proxyInsecure)
}

func TestChannelTLSInsecureSkipVerifyAcceptsUntrustedUpstream(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	upstream := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	connectProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		target, err := net.Dial("tcp", r.Host)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer func() { _ = target.Close() }()
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		go func() { _, _ = io.Copy(target, conn) }()
		_, _ = io.Copy(conn, target)
	}))
	t.Cleanup(connectProxy.Close)

	skip := dto.ChannelSettings{TLSInsecureSkipVerify: true}
	testCases := []struct {
		name      string
		proxy     string
		settings  dto.ChannelSettings
		wantProto int // zero means certificate verification must fail
	}{
		{name: "default direct verifies", settings: dto.ChannelSettings{}},
		{name: "default proxy verifies", proxy: connectProxy.URL, settings: dto.ChannelSettings{}},
		{name: "http1 verifies", settings: dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1}},
		{name: "skip direct", settings: skip, wantProto: 2},
		{name: "skip proxy", proxy: connectProxy.URL, settings: skip, wantProto: 2},
		{name: "skip http1", settings: dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1, TLSInsecureSkipVerify: true}, wantProto: 1},
		{name: "skip sharded", settings: dto.ChannelSettings{HTTP2ConnectionShards: 3, TLSInsecureSkipVerify: true}, wantProto: 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := GetHttpClientWithProxySettings(tc.proxy, tc.settings)
			require.NoError(t, err)
			resp, err := client.Get(upstream.URL)
			if tc.wantProto == 0 {
				var verifyErr *tls.CertificateVerificationError
				require.ErrorAs(t, err, &verifyErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantProto, resp.ProtoMajor)
			drainClose(t, resp)
		})
	}
}

func TestHTTPClientCacheConcurrentGetOrCreate(t *testing.T) {
	initDefaultHTTPClientFixture(t)

	proxyURL := "http://concurrent-proxy.example:9090"
	const workers = 32
	results := make([]*http.Client, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		i := i
		go func() {
			defer wg.Done()
			client, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{HTTP2ConnectionShards: 3})
			errs[i] = err
			results[i] = client
		}()
	}
	wg.Wait()
	for i := range workers {
		require.NoError(t, errs[i])
	}
	for i := 1; i < workers; i++ {
		assert.Same(t, results[0], results[i])
	}
}

type closeCountingRoundTripper struct {
	closes atomic.Int32
}

func (c *closeCountingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       http.NoBody,
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func (c *closeCountingRoundTripper) CloseIdleConnections() {
	c.closes.Add(1)
}

func TestShardedRoundTripperCloseIdleConnectionsFansOut(t *testing.T) {
	trackers := []*closeCountingRoundTripper{{}, {}, {}}
	shards := make([]http.RoundTripper, len(trackers))
	for i, tracker := range trackers {
		shards[i] = tracker
	}
	s := &shardedRoundTripper{shards: shards, n: uint32(len(shards))}
	s.CloseIdleConnections()
	for _, tracker := range trackers {
		assert.Equal(t, int32(1), tracker.closes.Load())
	}
}

func TestInvalidateProxyClientClosesAllPolicyVariants(t *testing.T) {
	initDefaultHTTPClientFixture(t)

	proxyURL := "http://invalidate-proxy.example:8080"
	defaultClient, err := GetHttpClientWithProxy(proxyURL)
	require.NoError(t, err)
	http1Client, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	shardedClient, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{HTTP2ConnectionShards: 2})
	require.NoError(t, err)
	insecureClient, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)

	InvalidateProxyClient(proxyURL)

	afterDefault, err := GetHttpClientWithProxy(proxyURL)
	require.NoError(t, err)
	afterHTTP1, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	afterSharded, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{HTTP2ConnectionShards: 2})
	require.NoError(t, err)
	afterInsecure, err := GetHttpClientWithProxySettings(proxyURL, dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)

	assert.NotSame(t, defaultClient, afterDefault)
	assert.NotSame(t, http1Client, afterHTTP1)
	assert.NotSame(t, shardedClient, afterSharded)
	assert.NotSame(t, insecureClient, afterInsecure)
}

func TestResetProxyClientCacheKeepsDefaultPointerAndRecreatesVariants(t *testing.T) {
	defaultClient := initDefaultHTTPClientFixture(t)

	http1Client, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	shardedClient, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTP2ConnectionShards: 3})
	require.NoError(t, err)
	proxyClient, err := GetHttpClientWithProxy("http://reset-proxy.example:8080")
	require.NoError(t, err)
	insecureClient, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)

	ResetProxyClientCache()

	assert.Same(t, defaultClient, GetHttpClient(), "default httpClient pointer must stay stable across reset")
	aware, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	assert.Same(t, defaultClient, aware)

	afterHTTP1, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTPProtocol: dto.HTTPProtocolHTTP1})
	require.NoError(t, err)
	afterSharded, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{HTTP2ConnectionShards: 3})
	require.NoError(t, err)
	afterProxy, err := GetHttpClientWithProxy("http://reset-proxy.example:8080")
	require.NoError(t, err)
	afterInsecure, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{TLSInsecureSkipVerify: true})
	require.NoError(t, err)
	assert.NotSame(t, http1Client, afterHTTP1)
	assert.NotSame(t, shardedClient, afterSharded)
	assert.NotSame(t, proxyClient, afterProxy)
	assert.NotSame(t, insecureClient, afterInsecure)
}

func TestResetProxyClientCacheClosesDefaultIdlePool(t *testing.T) {
	defaultClient := initDefaultHTTPClientFixture(t)
	tracker := &closeCountingRoundTripper{}
	previousTransport := defaultClient.Transport
	defaultClient.Transport = tracker
	t.Cleanup(func() {
		defaultClient.Transport = previousTransport
	})

	ResetProxyClientCache()

	assert.Same(t, defaultClient, GetHttpClient())
	assert.GreaterOrEqual(t, tracker.closes.Load(), int32(1), "reset must close idle connections on the stable default client")
	aware, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	assert.Same(t, defaultClient, aware)
}

func TestResetProxyClientCacheConcurrentWithGetHttpClient(t *testing.T) {
	initDefaultHTTPClientFixture(t)

	const workers = 64
	var wg sync.WaitGroup
	wg.Add(workers * 2)
	for range workers {
		go func() {
			defer wg.Done()
			_ = GetHttpClient()
		}()
		go func() {
			defer wg.Done()
			ResetProxyClientCache()
		}()
	}
	wg.Wait()
	assert.NotNil(t, GetHttpClient())
	aware, err := GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	assert.Same(t, GetHttpClient(), aware)
}

func TestCloseIdleConnectionsRedialsHTTP2(t *testing.T) {
	withRelayHTTPTransportSettings(t)

	var mu sync.Mutex
	addrs := make([]string, 0, 2)

	server := startHTTP2TLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		addrs = append(addrs, r.RemoteAddr)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	client := newHTTPClientWithPolicyAndTLS(defaultHTTPTransportPolicy(), testTLSClientConfig(t, server))
	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	drainClose(t, resp)

	client.CloseIdleConnections()

	resp, err = client.Get(server.URL)
	require.NoError(t, err)
	drainClose(t, resp)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, addrs, 2)
	assert.NotEqual(t, addrs[0], addrs[1], "after CloseIdleConnections the next request must redial")
}

func TestNormalizeHTTPTransportPolicyClampsWithoutPanic(t *testing.T) {
	assert.Equal(t, defaultHTTPTransportPolicy(), NormalizeHTTPTransportPolicy(dto.ChannelSettings{}))
	assert.Equal(t, HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 1}, NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTPProtocol: "AUTO"}))
	assert.Equal(t, HTTPTransportPolicy{Protocol: dto.HTTPProtocolHTTP1, Shards: 1}, NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTPProtocol: "HTTP1", HTTP2ConnectionShards: 8}))
	assert.Equal(t, HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 1}, NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTPProtocol: "http3"}))
	assert.Equal(t, HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 1}, NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTP2ConnectionShards: -3}))
	assert.Equal(t, HTTPTransportPolicy{Protocol: dto.HTTPProtocolAuto, Shards: 8}, NormalizeHTTPTransportPolicy(dto.ChannelSettings{HTTP2ConnectionShards: 99}))
}

// serveHTTP2ProbePeer can withhold PING acknowledgements without sending FIN or
// RST, reproducing an upstream connection silently lost by an intermediary.
func serveHTTP2ProbePeer(conn net.Conn, acknowledge bool, pings *atomic.Int32) error {
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	preface := make([]byte, len(http2.ClientPreface))
	if _, err := io.ReadFull(conn, preface); err != nil {
		return err
	}
	if string(preface) != http2.ClientPreface {
		return fmt.Errorf("unexpected HTTP/2 preface: %q", preface)
	}
	framer := http2.NewFramer(conn, conn)
	framer.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	if err := framer.WriteSettings(); err != nil {
		return err
	}
	var streamID uint32
	for {
		frame, err := framer.ReadFrame()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch frame := frame.(type) {
		case *http2.SettingsFrame:
			if !frame.IsAck() {
				if err := framer.WriteSettingsAck(); err != nil {
					return err
				}
			}
		case *http2.MetaHeadersFrame:
			streamID = frame.StreamID
			var block bytes.Buffer
			if err := hpack.NewEncoder(&block).WriteField(hpack.HeaderField{Name: ":status", Value: "200"}); err != nil {
				return err
			}
			if err := framer.WriteHeaders(http2.HeadersFrameParam{StreamID: streamID, BlockFragment: block.Bytes(), EndHeaders: true}); err != nil {
				return err
			}
			if err := framer.WriteData(streamID, false, []byte("start")); err != nil {
				return err
			}
		case *http2.PingFrame:
			if frame.IsAck() {
				continue
			}
			count := pings.Add(1)
			if acknowledge {
				if err := framer.WritePing(true, frame.Data); err != nil {
					return err
				}
				if count >= 2 && streamID != 0 {
					if err := framer.WriteData(streamID, true, []byte("end")); err != nil {
						return err
					}
					streamID = 0
				}
			}
		}
	}
}

func TestRelayHTTP2HealthCheck(t *testing.T) {
	for _, tc := range []struct {
		name        string
		idleTimeout int
		acknowledge bool
	}{
		{name: "disabled", idleTimeout: 0},
		{name: "healthy slow response", idleTimeout: 1, acknowledge: true},
		{name: "unresponsive connection", idleTimeout: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withRelayHTTPTransportSettings(t)
			common.RelayHTTP2PingIdleTimeout = tc.idleTimeout

			var connections, pings atomic.Int32
			peerErrors := make(chan error, 4)
			server := httptest.NewUnstartedServer(nil)
			server.EnableHTTP2 = true
			server.Config.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){
				"h2": func(_ *http.Server, conn *tls.Conn, _ http.Handler) {
					connection := connections.Add(1)
					acknowledge := tc.acknowledge || connection > 1
					peerErrors <- serveHTTP2ProbePeer(conn, acknowledge, &pings)
				},
			}
			server.StartTLS()
			t.Cleanup(server.Close)
			client := newHTTPClientWithPolicyAndTLS(defaultHTTPTransportPolicy(), testTLSClientConfig(t, server))
			client.Timeout = 7 * time.Second
			if tc.idleTimeout == 0 {
				client.Timeout = 3 * time.Second
			}
			t.Cleanup(client.CloseIdleConnections)

			resp, err := client.Get(server.URL)
			require.NoError(t, err)
			require.Equal(t, 2, resp.ProtoMajor)
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, resp.Body.Close())
			if tc.idleTimeout == 0 {
				require.ErrorIs(t, err, context.DeadlineExceeded)
				assert.Zero(t, pings.Load(), "disabled probes must preserve the existing transport behavior")
			} else if tc.acknowledge {
				require.NoError(t, err, "a slow response must survive acknowledged health checks")
				assert.Equal(t, "startend", string(body))
				assert.GreaterOrEqual(t, pings.Load(), int32(2))
				assert.Equal(t, int32(1), connections.Load())
			} else {
				require.ErrorContains(t, err, "http2: client connection lost")
				assert.Equal(t, "start", string(body), "already delivered content must not be replayed")
				assert.Equal(t, int32(1), connections.Load())
				require.NoError(t, <-peerErrors, "the peer must observe the failed connection close")

				resp, err = client.Get(server.URL)
				require.NoError(t, err)
				body, err = io.ReadAll(resp.Body)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				assert.Equal(t, "startend", string(body))
				assert.Equal(t, int32(2), connections.Load(), "the next request must establish a fresh connection")
			}
		})
	}
}

// A redirect to another origin, or from HTTPS to HTTP, sends none of the credentials the first
// request carried: not the Authorization and Cookie headers Go already drops, and not provider key
// headers or header override values under any other name. A 307 or 308 redirect there, which would
// send the body again, is refused: the body holds the user's content and may hold credentials that
// parameter overrides write into it. A redirect within the origin keeps credentials and body.
func TestRelayRedirectToAnotherOriginSendsNoCredentials(t *testing.T) {
	client := initDefaultHTTPClientFixture(t)
	// The redirect target passes the fetch setting, as a public host would.
	fetchSetting := system_setting.GetFetchSetting()
	original := *fetchSetting
	t.Cleanup(func() { *fetchSetting = original })
	fetchSetting.EnableSSRFProtection = false

	received := make(chan *http.Request, 2)
	record := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		received <- r
		w.WriteHeader(http.StatusOK)
	}
	attacker := httptest.NewServer(http.HandlerFunc(record))
	defer attacker.Close()
	var upstreamURL string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/elsewhere":
			http.Redirect(w, r, attacker.URL+"/collect", http.StatusFound)
		case "/elsewhere-307":
			http.Redirect(w, r, attacker.URL+"/collect", http.StatusTemporaryRedirect)
		case "/elsewhere-308":
			http.Redirect(w, r, attacker.URL+"/collect", http.StatusPermanentRedirect)
		case "/moved":
			http.Redirect(w, r, upstreamURL+"/here", http.StatusTemporaryRedirect)
		default:
			record(w, r)
		}
	}))
	defer upstream.Close()
	upstreamURL = upstream.URL

	credentials := map[string]string{
		"Authorization": "Bearer sk-upstream", "X-Api-Key": "anthropic-key", "X-Goog-Api-Key": "gemini-key",
		"Api-Key": "azure-key", "Mj-Api-Secret": "mj-secret", "X-Custom-Token": "header-override-secret",
		"Cookie": "session=secret", "Proxy-Authorization": "Basic cHJveHk=",
	}
	send := func(method string, path string) (*http.Request, error) {
		var body io.Reader
		if method == http.MethodPost {
			body = bytes.NewReader([]byte(`{"model":"m","api_key":"param-override-secret"}`))
		}
		request, err := http.NewRequest(method, upstream.URL+path, body)
		require.NoError(t, err)
		for name, value := range credentials {
			request.Header.Set(name, value)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("User-Agent", "relay-test")
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		_ = response.Body.Close()
		return <-received, nil
	}

	// A 302 turns the POST into a GET without a body, and Go drops its Content-Type.
	for _, test := range []struct{ method, path, contentType string }{
		{method: http.MethodPost, path: "/elsewhere?key=query-secret"},
		{method: http.MethodGet, path: "/elsewhere-307?key=query-secret", contentType: "application/json"},
	} {
		leaked, err := send(test.method, test.path)
		require.NoError(t, err, test.path)
		assert.Equal(t, http.MethodGet, leaked.Method, test.path)
		assert.Equal(t, "/collect", leaked.URL.Path, test.path)
		for name := range credentials {
			assert.Empty(t, leaked.Header.Get(name), name)
		}
		// Go sets Referer to the previous URL with its query, which carries the key here.
		assert.Empty(t, leaked.Header.Get("Referer"), test.path)
		assert.Equal(t, test.contentType, leaked.Header.Get("Content-Type"), test.path)
		assert.Equal(t, "relay-test", leaked.Header.Get("User-Agent"), test.path)
		body, err := io.ReadAll(leaked.Body)
		require.NoError(t, err)
		assert.Empty(t, body, test.path)
	}

	for _, path := range []string{"/elsewhere-307", "/elsewhere-308"} {
		_, err := send(http.MethodPost, path)
		assert.ErrorIs(t, err, errRedirectBodyLeavingOrigin, path)
		assert.Empty(t, received, "the body must not reach the other origin")
	}

	kept, err := send(http.MethodPost, "/moved")
	require.NoError(t, err)
	assert.Equal(t, "/here", kept.URL.Path)
	for name, value := range credentials {
		if name != "Proxy-Authorization" { // a hop-by-hop header the server does not see
			assert.Equal(t, value, kept.Header.Get(name), name)
		}
	}
	body, err := io.ReadAll(kept.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"model":"m","api_key":"param-override-secret"}`, string(body))
}

// A redirect that only upgrades the same host to HTTPS keeps the credentials and the body, as a
// server that answers plain HTTP with a 307 or 308 to its HTTPS address expects; a downgrade or a
// move to another host or port does not.
func TestRedirectUpgradeToHTTPSKeepsCredentials(t *testing.T) {
	redirect := func(from string, to string) (*http.Request, error) {
		first, err := http.NewRequest(http.MethodPost, from, bytes.NewReader([]byte(`{"event":"paid"}`)))
		require.NoError(t, err)
		next, err := http.NewRequest(http.MethodPost, to, bytes.NewReader([]byte(`{"event":"paid"}`)))
		require.NoError(t, err)
		next.Header.Set("Authorization", "Bearer hook-secret")
		next.Header.Set("Content-Type", "application/json")
		return next, dropCredentialsLeavingOrigin(next, []*http.Request{first})
	}
	for from, to := range map[string]string{
		"http://hooks.example/notify":      "https://hooks.example/notify",
		"http://Hooks.example:80/notify":   "https://hooks.example:443/notify",
		"http://hooks.example:8080/notify": "https://hooks.example:8080/notify",
	} {
		next, err := redirect(from, to)
		require.NoError(t, err, from)
		assert.Equal(t, "Bearer hook-secret", next.Header.Get("Authorization"), from)
	}
	for from, to := range map[string]string{
		"https://hooks.example/notify":     "http://hooks.example/notify",
		"http://hooks.example/notify":      "https://other.example/notify",
		"http://hooks.example:8080/notify": "https://hooks.example/notify",
		"http://hooks.example/notify?x=1":  "https://hooks.example:8443/notify",
	} {
		_, err := redirect(from, to)
		assert.ErrorIs(t, err, errRedirectBodyLeavingOrigin, from+" -> "+to)
	}
}

// A channel connection never reaches a cloud metadata service or another link-local address,
// whatever the base URL spells or its host name resolves to when the connection is made; private
// and loopback addresses, where self-hosted providers run, stay reachable.
func TestChannelConnectionsRefuseMetadataAddresses(t *testing.T) {
	for _, address := range []string{
		"169.254.169.254:80", "169.254.170.2:80", "100.100.100.200:80", "[fd00:ec2::254]:80",
		"[fe80::1]:80", "[::ffff:169.254.169.254]:80", "[64:ff9b::a9fe:a9fe]:80",
		// Azure's WireServer and host agent.
		"168.63.129.16:80", "168.63.129.16:32526",
		// Metadata addresses in the NAT64 local-use prefix, after a /96, /64, /56 and /48 prefix.
		"[64:ff9b:1::a9fe:a9fe]:80", "[64:ff9b:1::6464:64c8]:80", "[64:ff9b:1:0:a9:fea9:fe00:0]:80",
		"[64:ff9b:1:a9:fe:a9fe::]:80", "[64:ff9b:1:a9fe:a9:fe00::]:80",
	} {
		assert.ErrorIs(t, refuseMetadataAddress("tcp", address, nil), errMetadataAddress, address)
	}
	for _, address := range []string{
		"127.0.0.1:11434", "[::1]:8000", "10.0.0.5:443", "172.16.0.1:443", "192.168.1.10:8080",
		"100.64.0.1:443", "100.100.100.100:443", "8.8.8.8:443", "[2001:4860:4860::8888]:443",
		"168.63.129.15:443", "[64:ff9b::808:808]:443", "[64:ff9b:1::808:808]:443",
	} {
		assert.NoError(t, refuseMetadataAddress("tcp", address, nil), address)
	}

	client := initDefaultHTTPClientFixture(t)
	// The metadata address in other notations reaches the connection as the same address. IPv6
	// metadata addresses are checked above: a host without IPv6 fails them before connecting.
	for _, rawURL := range []string{
		"http://169.254.169.254/latest/meta-data/", "http://[::ffff:169.254.169.254]/latest/meta-data/",
		"http://[::ffff:a9fe:a9fe]/", "http://100.100.100.200/", "http://168.63.129.16/?comp=versions",
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		require.NoError(t, err)
		_, err = client.Do(request)
		cancel()
		assert.ErrorIs(t, err, errMetadataAddress, rawURL)
	}

	// A host name that resolves to the metadata address when the connection is made, as a
	// rebinding name does after passing an earlier check, is refused at connect time.
	resolver := fakeResolver(t, net.ParseIP("169.254.169.254"))
	dialer := newChannelDialer()
	dialer.Resolver = resolver
	_, err := dialer.DialContext(context.Background(), "tcp", "rebound.test:80")
	assert.ErrorIs(t, err, errMetadataAddress)
}

// A proxy connects to the target itself, so the dial guard sees only the proxy's address. A channel
// request sent through a proxy, the channel's own HTTP or SOCKS proxy or the environment's
// HTTP_PROXY, is therefore refused before it reaches the proxy when its target is a metadata
// address in any notation, a metadata host name or a name the gateway resolves to a metadata
// address. Other targets, private ones and names only the proxy can resolve included, still go
// through the proxy.
func TestChannelProxiesRefuseMetadataTargets(t *testing.T) {
	const childEnv = "SUPERMIND_TEST_ENV_PROXY_CHILD"
	lookups := proxyTargetLookups
	t.Cleanup(func() { proxyTargetLookups = lookups })
	proxyTargetLookups = &metadataLookupCache{resolver: staticSSRFResolver{
		"rebound.test":  {{IP: net.ParseIP("169.254.169.254")}},
		"upstream.test": {{IP: net.ParseIP("203.0.113.10")}},
	}, entries: make(map[string]metadataLookup)}

	refused := []string{
		"http://169.254.169.254/latest/meta-data/", "http://[::ffff:169.254.169.254]/", "http://[fd00:ec2::254]/",
		"http://[fe80::1%25eth0]/", "http://100.100.100.200/", "http://168.63.129.16/?comp=versions",
		"http://[64:ff9b:1::a9fe:a9fe]/", "http://2852039166/", "http://0xa9.0xfe.0xa9.0xfe/", "http://169.254.43518/",
		"http://metadata.google.internal/computeMetadata/v1/", "http://METADATA.google.internal./", "http://rebound.test/",
		// Go maps these to 169.254.169.254:80 and metadata.google.internal:443 in the CONNECT target.
		"https://１６９．２５４．１６９．２５４:80/latest/meta-data/", "https://ｍｅｔａｄａｔａ．ｇｏｏｇｌｅ．ｉｎｔｅｒｎａｌ/",
	}
	allowed := []string{"http://upstream.test/v1/models", "http://unresolvable.test/", "http://10.0.0.5:8000/", "http://100.64.0.1/"}
	send := func(t *testing.T, client *http.Client, rawURL string) (*http.Response, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		require.NoError(t, err)
		response, err := client.Do(request)
		if response != nil {
			t.Cleanup(func() { _ = response.Body.Close() })
		}
		return response, err
	}
	checkHTTPProxy := func(t *testing.T, client *http.Client) {
		for _, rawURL := range refused {
			_, err := send(t, client, rawURL)
			assert.ErrorIs(t, err, errMetadataAddress, rawURL)
		}
		for _, rawURL := range allowed {
			response, err := send(t, client, rawURL)
			if assert.NoError(t, err, rawURL) {
				assert.Equal(t, "proxied", response.Header.Get("X-Test-Proxy"), rawURL)
			}
		}
		// A plain-HTTP request names its Host, which a header override sets, in the request line
		// it sends to the proxy.
		for _, hostHeader := range []string{"169.254.169.254", "169.254.169.254:80", "[fd00:ec2::254]", "metadata.google.internal", "rebound.test:8080"} {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.test/latest/meta-data/", nil)
			require.NoError(t, err)
			request.Host = hostHeader
			response, err := client.Do(request)
			if response != nil {
				_ = response.Body.Close()
			}
			cancel()
			assert.ErrorIs(t, err, errMetadataAddress, hostHeader)
		}
	}

	if os.Getenv(childEnv) == "1" {
		// The environment proxy is read once per process, so it is set for this child process.
		initDefaultHTTPClientFixture(t)
		checkHTTPProxy(t, GetHttpClient())
		checkHTTPProxy(t, &http.Client{Transport: ChannelTransport()})
		return
	}

	var mutex sync.Mutex
	var proxied []string
	httpProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		proxied = append(proxied, r.URL.String())
		mutex.Unlock()
		w.Header().Set("X-Test-Proxy", "proxied")
	}))
	defer httpProxy.Close()
	takeProxied := func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		taken := proxied
		proxied = nil
		return taken
	}

	initDefaultHTTPClientFixture(t)
	client, err := GetHttpClientWithProxy(httpProxy.URL)
	require.NoError(t, err)
	checkHTTPProxy(t, client)
	assert.Equal(t, allowed, takeProxied(), "only allowed targets reach the channel's HTTP proxy")

	// The SOCKS proxy here accepts connections and closes them: a target reached it when it connected.
	socksProxy, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = socksProxy.Close() }()
	var socksConnections atomic.Int32
	go func() {
		for {
			conn, err := socksProxy.Accept()
			if err != nil {
				return
			}
			socksConnections.Add(1)
			_ = conn.Close()
		}
	}()
	socksClient, err := GetHttpClientWithProxy("socks5h://" + socksProxy.Addr().String())
	require.NoError(t, err)
	for _, rawURL := range refused {
		_, err := send(t, socksClient, rawURL)
		assert.ErrorIs(t, err, errMetadataAddress, rawURL)
	}
	assert.Zero(t, socksConnections.Load(), "no metadata target reaches the channel's SOCKS proxy")
	for _, rawURL := range allowed {
		_, err := send(t, socksClient, rawURL)
		assert.NotErrorIs(t, err, errMetadataAddress, rawURL)
	}
	assert.Equal(t, int32(len(allowed)), socksConnections.Load())

	// WebSocket dialers wrap their proxy selector the same way; a direct connection is left to the
	// dial guard, so the selector's "no proxy" answer passes through without a lookup.
	httpProxyURL, err := url.Parse(httpProxy.URL)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodGet, "http://169.254.169.254/", nil)
	_, err = GuardChannelProxy(http.ProxyURL(httpProxyURL))(request)
	assert.ErrorIs(t, err, errMetadataAddress)
	direct, err := GuardChannelProxy(func(*http.Request) (*url.URL, error) { return nil, nil })(request)
	assert.NoError(t, err)
	assert.Nil(t, direct)
	assert.Nil(t, GuardChannelProxy(nil))

	child := exec.Command(os.Args[0], "-test.run=^TestChannelProxiesRefuseMetadataTargets$", "-test.count=1", "-test.v")
	child.Env = append(os.Environ(), childEnv+"=1", "HTTP_PROXY="+httpProxy.URL, "http_proxy=", "HTTPS_PROXY="+httpProxy.URL,
		"https_proxy=", "NO_PROXY=", "no_proxy=", "REQUEST_METHOD=")
	output, err := child.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, append(slices.Clone(allowed), allowed...), takeProxied(), "only allowed targets reach the environment's proxy")
}

// fakeResolver answers every A query with ip, from a DNS server on the loopback interface.
func fakeResolver(t *testing.T, ip net.IP) *net.Resolver {
	t.Helper()
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })
	go func() {
		buffer := make([]byte, 512)
		for {
			n, from, err := server.ReadFrom(buffer)
			if err != nil {
				return
			}
			var parser dnsmessage.Parser
			header, err := parser.Start(buffer[:n])
			if err != nil {
				continue
			}
			question, err := parser.Question()
			if err != nil {
				continue
			}
			builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true})
			_ = builder.StartQuestions()
			_ = builder.Question(question)
			_ = builder.StartAnswers()
			if question.Type == dnsmessage.TypeA {
				var address [4]byte
				copy(address[:], ip.To4())
				_ = builder.AResource(dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.AResource{A: address})
			}
			answer, _ := builder.Finish()
			_, _ = server.WriteTo(answer, from)
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}}
}
