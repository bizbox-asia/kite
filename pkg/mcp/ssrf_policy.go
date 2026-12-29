package mcp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func isHTTP(raw string) bool {
	return len(raw) >= 7 && (raw[:7] == "http://" || (len(raw) >= 8 && raw[:8] == "https://"))
}

func isBlockedSSRFIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network"), CGNAT 100.64.0.0/10, 192.0.0.0/24, 198.18.0.0/15
		if ip4[0] == 0 {
			return true
		}
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return true
		}
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
	} else if ip16 := ip.To16(); ip16 != nil {
		// NAT64 64:ff9b::/96
		if ip16[0] == 0x00 && ip16[1] == 0x64 && ip16[2] == 0xff && ip16[3] == 0x9b &&
			ip16[4] == 0 && ip16[5] == 0 && ip16[6] == 0 && ip16[7] == 0 &&
			ip16[8] == 0 && ip16[9] == 0 && ip16[10] == 0 && ip16[11] == 0 {
			return true
		}
	}
	return false
}

func isNonCanonicalIPv4(host string) bool {
	if host == "" {
		return false
	}
	if _, err := strconv.ParseUint(host, 0, 32); err == nil {
		return true
	}
	if strings.HasPrefix(host, "0x") || strings.HasPrefix(host, "0X") {
		return true
	}
	parts := strings.Split(host, ".")
	if len(parts) >= 2 && len(parts) <= 4 {
		allNum := true
		hasNonCanonical := len(parts) < 4
		for _, p := range parts {
			if p == "" {
				allNum = false
				break
			}
			if _, err := strconv.ParseUint(p, 0, 32); err != nil {
				allNum = false
				break
			}
			if (len(p) > 1 && p[0] == '0') || strings.HasPrefix(p, "0x") || strings.HasPrefix(p, "0X") {
				hasNonCanonical = true
			}
		}
		if allNum && hasNonCanonical {
			return true
		}
	}
	return false
}

func ssrfPolicyError(format string, args ...any) error {
	return &kite.KiteError{
		Code:    kite.ErrCodePolicyDenied,
		Message: fmt.Sprintf(format, args...),
	}
}

func validateNavigationURL(raw string, allowPrivate bool) error {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return &kite.KiteError{
			Code:    kite.ErrCodeInvalidArg,
			Message: fmt.Sprintf("invalid URL %q: only http and https are supported", raw),
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return &kite.KiteError{
			Code:    kite.ErrCodeInvalidArg,
			Message: fmt.Sprintf("invalid URL %q", raw),
		}
	}
	if allowPrivate {
		return nil
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ssrfPolicyError("navigation to private/local host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if isNonCanonicalIPv4(host) {
		return ssrfPolicyError("navigation to non-canonical IPv4 host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedSSRFIP(ip) {
			return ssrfPolicyError("navigation to private/loopback IP %q is blocked (pass --allow-private-net to allow)", host)
		}
		return nil
	}
	dnsCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(dnsCtx, host)
	if err != nil {
		return ssrfPolicyError("navigation to %q could not be resolved: %v (pass --allow-private-net to allow private/local hosts)", host, err)
	}
	for _, a := range addrs {
		if isBlockedSSRFIP(a.IP) {
			return ssrfPolicyError("navigation to %q resolved to blocked IP %q (pass --allow-private-net to allow)", host, a.IP.String())
		}
	}
	return nil
}

// validateNavigationRedirects preflights the redirect chain for tools such as
// lighthouse_audit that run an external browser which cannot share Kite's
// Fetch-based guard. Every redirect target is validated before it is followed.
func validateNavigationRedirects(ctx context.Context, rawURL string, allowPrivate bool) error {
	return validateNavigationRedirectsWithCheck(ctx, rawURL, allowPrivate, nil)
}

func validateNavigationRedirectsWithCheck(ctx context.Context, rawURL string, allowPrivate bool, check func(string) error) error {
	if allowPrivate && check == nil {
		return nil
	}
	if check != nil {
		if err := check(rawURL); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes=0-0")
	var blocked error
	tr := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			host, port, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				return nil, splitErr
			}
			if ip := net.ParseIP(host); ip != nil {
				if !allowPrivate && isBlockedSSRFIP(ip) {
					blocked = ssrfPolicyError("navigation to blocked IP %q is blocked", host)
					return nil, blocked
				}
				return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dctx, network, addr)
			}
			ips, lErr := net.DefaultResolver.LookupIPAddr(dctx, host)
			if lErr != nil {
				return nil, lErr
			}
			for _, ip := range ips {
				if !allowPrivate && isBlockedSSRFIP(ip.IP) {
					blocked = ssrfPolicyError("navigation to %q resolved to blocked IP %q", host, ip.IP.String())
					return nil, blocked
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses for %q", host)
			}
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: tr,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if check != nil {
				if err := check(next.URL.String()); err != nil {
					blocked = err
					return err
				}
			}
			if err := validateNavigationURL(next.URL.String(), allowPrivate); err != nil {
				blocked = err
				return err
			}
			return nil
		},
	}
	resp, doErr := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if blocked != nil {
		return blocked
	}
	if doErr != nil {
		return ssrfPolicyError("navigation preflight failed: %v", doErr)
	}
	return nil
}
