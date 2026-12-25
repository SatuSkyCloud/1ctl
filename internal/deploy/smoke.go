package deploy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/pkg/browser"
)

// PublicURLSmokeResult holds the outcome of a single smoke-test probe.
type PublicURLSmokeResult struct {
	Ready      bool
	StatusCode int
	Reason     string
	Path       string
}

// SmokePathCandidates returns the URL paths to probe for a deployment smoke
// test. When an explicit path is given (from --health-path or satusky.toml
// [checks].health_path), it is the only candidate. Otherwise the fallback
// order is /health then /.
func SmokePathCandidates(explicitPath string) []string {
	if explicitPath != "" {
		return []string{explicitPath}
	}
	return []string{"/health", "/"}
}

// CheckPublicURLSmoke probes a base URL (https://domain) against one or more
// HTTP paths and returns the first successful result. In non-strict mode
// (strict=false), 401/403/404 are accepted as proof of platform reachability.
func CheckPublicURLSmoke(baseURL string, paths []string, strict bool) PublicURLSmokeResult {
	if len(paths) == 0 {
		paths = SmokePathCandidates("")
	}

	var failureReasons []string
	var lastFailure PublicURLSmokeResult
	for _, path := range paths {
		result := CheckPublicURLSmokeAtPath(baseURL, path, strict)
		if result.Ready {
			return result
		}
		failureReasons = append(failureReasons, fmt.Sprintf("%s: %s", path, result.Reason))
		lastFailure = result
	}

	if len(failureReasons) == 1 {
		return lastFailure
	}
	return PublicURLSmokeResult{
		Ready:      false,
		Reason:     strings.Join(failureReasons, "; "),
		Path:       lastFailure.Path,
		StatusCode: lastFailure.StatusCode,
	}
}

// CheckPublicURLSmokeAtPath probes a single URL path and returns the result.
// smokeResolver returns the system resolver, unless SMOKE_DNS_RESOLVER pins a
// specific server ("1.1.1.1" or "1.1.1.1:53") for environments whose default
// resolver cannot see the edge.
func smokeResolver() *net.Resolver {
	if pin := strings.TrimSpace(os.Getenv("SMOKE_DNS_RESOLVER")); pin != "" {
		server := pin
		if !strings.Contains(server, ":") {
			server += ":53"
		}
		return &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: 3 * time.Second}
				return d.DialContext(ctx, "udp", server)
			},
		}
	}
	return net.DefaultResolver
}

func CheckPublicURLSmokeAtPath(baseURL, path string, strict bool) PublicURLSmokeResult {
	targetURL := strings.TrimRight(baseURL, "/") + path
	// Resolve through the host's resolver. A hardcoded 8.8.8.8 was used here and
	// it is unreachable from many environments — a GitHub Actions runner among
	// them — so every smoke failed, VerifyApplication() was always false, and a
	// healthy deployment ended at "timeout waiting for verified deployment
	// readiness". The platform had the identical bug in its DNS status check
	// (#605) and fixed it the same way: the system resolver, with an override for
	// callers that need a specific server. publicDialer asks the domain's own
	// name servers first, and falls back to the system resolver.
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: newPublicDialer().DialContext,
		},
	}
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return PublicURLSmokeResult{Ready: false, Reason: fmt.Sprintf("failed to build request: %s", err.Error()), Path: path}
	}

	resp, err := client.Do(req)
	if err != nil {
		return PublicURLSmokeResult{Ready: false, Reason: fmt.Sprintf("request failed: %s", err.Error()), Path: path}
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			_ = closeErr
		}
	}()

	if resp.StatusCode >= http.StatusBadRequest {
		if !strict && isReachabilityStatus(resp.StatusCode) {
			return PublicURLSmokeResult{
				Ready:      true,
				StatusCode: resp.StatusCode,
				Path:       path,
			}
		}
		return PublicURLSmokeResult{
			Ready:      false,
			StatusCode: resp.StatusCode,
			Reason:     fmt.Sprintf("unexpected HTTP status: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode)),
			Path:       path,
		}
	}

	return PublicURLSmokeResult{
		Ready:      true,
		StatusCode: resp.StatusCode,
		Path:       path,
	}
}

// IsReachabilityStatus returns true for HTTP status codes that still prove
// DNS/TLS/routing worked (platform reachable).
func IsReachabilityStatus(code int) bool {
	return code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusNotFound
}

func isReachabilityStatus(code int) bool {
	return IsReachabilityStatus(code)
}

// OpenBrowser opens the given URL in the user's default browser.
func OpenBrowser(targetURL string) error {
	if targetURL == "" {
		return fmt.Errorf("no URL to open")
	}
	parsed, err := url.ParseRequestURI(targetURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	switch parsed.Scheme {
	case "http", "https":
		return browser.OpenURL(parsed.String())
	default:
		return fmt.Errorf("unsupported URL scheme: %s", parsed.Scheme)
	}
}
