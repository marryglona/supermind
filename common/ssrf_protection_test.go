package common

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSRFProtectionRejectsLiteralPrivateAndReservedIPs(t *testing.T) {
	protection := &SSRFProtection{
		AllowPrivateIp:   false,
		DomainFilterMode: false,
		IpFilterMode:     false,
	}

	tests := []struct {
		host    string
		allowed bool
	}{
		{host: "127.0.0.1"},
		{host: "10.0.0.1"},
		{host: "169.254.169.254"},
		{host: "fc00::1"},
		{host: "::ffff:127.0.0.1"},
		// IPv6 forms that embed or translate to an IPv4 address.
		{host: "::7f00:1"},                                // IPv4-compatible ::127.0.0.1
		{host: "::a9fe:a9fe"},                             // IPv4-compatible ::169.254.169.254
		{host: "::ffff:0:a9fe:a9fe"},                      // IPv4-translated ::ffff:0:169.254.169.254
		{host: "2002:7f00:1::1"},                          // 6to4 for 127.0.0.1
		{host: "2002:a9fe:a9fe::1"},                       // 6to4 for 169.254.169.254
		{host: "2002:808:808::1"},                         // 6to4 relays reach any IPv4 address
		{host: "64:ff9b::a9fe:a9fe"},                      // NAT64 well-known prefix
		{host: "64:ff9b::7f00:1"},                         // NAT64 well-known prefix
		{host: "64:ff9b:1::a9fe:a9fe"},                    // NAT64 local-use prefix
		{host: "64:ff9b:1:ffff::a00:1"},                   // NAT64 local-use prefix
		{host: "2001:0:4136:e378:8000:63bf:3fff:fdd2"},    // Teredo
		{host: "2001:0:a9fe:a9fe:0:0:f5ff:fffe"},          // Teredo with a link-local server
		{host: "fec0::1"},                                 // Deprecated site-local
		{host: "93.184.216.34", allowed: true},            // Public IPv4
		{host: "2606:4700:4700::1111", allowed: true},     // Public IPv6
		{host: "2a00:1450:4001:80e::200e", allowed: true}, // Public IPv6
	}
	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			err := protection.ValidateNetworkTarget(test.host, 80)
			if test.allowed {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestSSRFProtectionAllowsPrivateIPWhenExplicitlyEnabled(t *testing.T) {
	protection := &SSRFProtection{
		AllowPrivateIp:   true,
		DomainFilterMode: false,
		IpFilterMode:     false,
	}

	require.NoError(t, protection.ValidateNetworkTarget("10.0.0.1", 80))
}

func TestSSRFProtectionRejectsResolvedPrivateIP(t *testing.T) {
	protection := &SSRFProtection{
		AllowPrivateIp:         false,
		DomainFilterMode:       false,
		IpFilterMode:           false,
		ApplyIPFilterForDomain: true,
	}

	require.NoError(t, protection.ValidateNetworkTarget("example.com", 80))
	require.Error(t, protection.ValidateResolvedIP("example.com", net.ParseIP("169.254.169.254")))
}

func TestNewSSRFProtectionFromFetchSettingParsesPortRanges(t *testing.T) {
	protection, err := NewSSRFProtectionFromFetchSetting(false, false, false, nil, nil, []string{"80", "8000-8001"}, true)
	require.NoError(t, err)

	require.NoError(t, protection.ValidateNetworkTarget("example.com", 8001))
	require.Error(t, protection.ValidateNetworkTarget("example.com", 9000))
}

// Other spellings of an internal address are rejected: IPv4-mapped IPv6 forms as the address they
// map, and decimal, hexadecimal, octal, shortened and absolute forms, which are not IP literals, as
// host names whose resolution is checked, so a resolver that maps them to the address is caught too.
func TestSSRFProtectionRejectsAlternativeAddressNotations(t *testing.T) {
	protection := &SSRFProtection{ApplyIPFilterForDomain: true, AllowedPorts: []int{80, 443}}
	for _, rawURL := range []string{
		"http://[::ffff:169.254.169.254]/", "http://[::ffff:a9fe:a9fe]/", "http://[0:0:0:0:0:ffff:7f00:1]/", "http://[::]/",
		"http://2852039166/", "http://0xA9FEA9FE/", "http://0251.0376.0251.0376/", "http://169.254.43518/",
		"http://127.1/", "http://0/", "http://169.254.169.254./", "http://localhost/", "http://%31%36%39.254.169.254/",
	} {
		require.Error(t, protection.ValidateURL(rawURL), rawURL)
	}
}

// Azure's WireServer and host agent address is not in the special-purpose registries, but every
// Azure VM reaches it, so it is refused like the other metadata addresses.
func TestSSRFProtectionRejectsAzureWireServer(t *testing.T) {
	protection := &SSRFProtection{ApplyIPFilterForDomain: true, AllowedPorts: []int{80, 443}}
	require.Error(t, protection.ValidateURL("http://168.63.129.16/?comp=versions"))
	require.Error(t, protection.ValidateResolvedIP("wire.example", net.ParseIP("168.63.129.16")))
	require.NoError(t, protection.ValidateNetworkTarget("168.63.129.15", 80))
	require.NoError(t, protection.ValidateNetworkTarget("168.63.129.17", 80))
}

// A host name with a trailing dot is the same absolute name, so it matches list entries written
// either way, in any letter case, in blocklist and allowlist mode.
func TestSSRFProtectionDomainListIgnoresTrailingDot(t *testing.T) {
	blocklist := &SSRFProtection{DomainList: []string{"blocked.example.com", "*.evil.example", "dotted.example.org."}}
	for _, host := range []string{
		"blocked.example.com", "blocked.example.com.", "BLOCKED.example.com.", "a.evil.example.", "evil.example.",
		"dotted.example.org", "dotted.example.org.",
	} {
		require.Error(t, blocklist.ValidateNetworkTarget(host, 443), host)
	}
	require.Error(t, blocklist.ValidateURL("https://blocked.example.com.:443/x"))
	require.NoError(t, blocklist.ValidateNetworkTarget("other.example.com.", 443))

	allowlist := &SSRFProtection{DomainFilterMode: true, DomainList: []string{"ok.example.com", "*.ok.example"}}
	for _, host := range []string{"ok.example.com", "ok.example.com.", "OK.example.com.", "a.ok.example."} {
		require.NoError(t, allowlist.ValidateNetworkTarget(host, 443), host)
	}
	require.Error(t, allowlist.ValidateNetworkTarget("other.example.com.", 443))
}
