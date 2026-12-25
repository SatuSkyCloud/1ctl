package deploy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"
)

// errNameNotPublished means the domain's own name servers do not have the name
// yet. The system resolver was not asked, so nothing cached the missing name.
var errNameNotPublished = errors.New("the DNS record is not published yet")

const (
	authoritativeLookupTimeout = 3 * time.Second
	publicDialTimeout          = 4 * time.Second
)

// publicDialer connects to a public hostname without ever asking the system
// resolver for a name that does not exist yet. A resolver remembers "no such
// name" for the zone's SOA minimum (30 minutes for satusky.com). One early
// question about a new app would then hide a working URL from the CLI, and
// from the user's browser, for that long.
type publicDialer struct {
	nameServers   func(ctx context.Context, zone string) ([]string, error)
	authoritative func(ctx context.Context, server, host string) (addrs []string, cname string, err error)
	dial          func(ctx context.Context, network, address string) (net.Conn, error)
}

func newPublicDialer() *publicDialer {
	return &publicDialer{
		nameServers:   lookupNameServers,
		authoritative: lookupAuthoritative,
		dial:          (&net.Dialer{Resolver: smokeResolver()}).DialContext,
	}
}

// DialContext is an http.Transport dialer.
func (d *publicDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	// A pinned resolver is an explicit choice; localhost and IPs need no DNS.
	if strings.TrimSpace(os.Getenv("SMOKE_DNS_RESOLVER")) != "" || net.ParseIP(host) != nil || isLocalhostDomain(host) {
		return d.dial(ctx, network, address)
	}
	addrs, published, err := d.resolve(ctx, host)
	if err != nil {
		// The name servers cannot be reached from here (for example, outbound
		// DNS is blocked). The system resolver is the only one left to ask.
		return d.dial(ctx, network, address)
	}
	if !published {
		return nil, fmt.Errorf("%s: %w", host, errNameNotPublished)
	}
	if len(addrs) == 0 {
		// The name exists but points at another zone, so it is safe to ask for.
		return d.dial(ctx, network, address)
	}
	// IPv4 first, with a limit per address: a computer with broken IPv6 must not
	// spend the whole request timeout on an address it cannot reach.
	slices.SortStableFunc(addrs, func(a, b string) int {
		return strings.Count(a, ":") - strings.Count(b, ":")
	})
	var lastErr error
	for _, addr := range addrs {
		dialCtx, cancel := context.WithTimeout(ctx, publicDialTimeout)
		conn, dialErr := d.dial(dialCtx, network, net.JoinHostPort(addr, port))
		cancel()
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

// resolve asks the zone's own name servers. An error means none of them gave a
// usable answer.
func (d *publicDialer) resolve(ctx context.Context, host string) (addrs []string, published bool, err error) {
	name := normalizeDomain(host)
	labels := strings.Split(name, ".")
	for i := 0; i+1 < len(labels); i++ {
		// Start at the parent: asking the system resolver about the name itself
		// is what this code avoids. An apex domain has no parent to start from,
		// but it exists already.
		if i == 0 && len(labels) > 2 {
			continue
		}
		servers, nsErr := d.nameServers(ctx, strings.Join(labels[i:], "."))
		if nsErr != nil || len(servers) == 0 {
			continue
		}
		var lastErr error
		for _, server := range servers {
			found, cname, lookupErr := d.authoritative(ctx, server, name)
			var dnsErr *net.DNSError
			switch {
			case lookupErr == nil:
				return found, len(found) > 0 || cname != "", nil
			case errors.As(lookupErr, &dnsErr) && dnsErr.IsNotFound:
				return nil, false, nil
			}
			lastErr = lookupErr
		}
		return nil, false, lastErr
	}
	return nil, false, fmt.Errorf("no name servers found for %s", name)
}

func lookupNameServers(ctx context.Context, zone string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, authoritativeLookupTimeout)
	defer cancel()
	records, err := net.DefaultResolver.LookupNS(ctx, zone+".")
	if err != nil {
		return nil, err
	}
	servers := make([]string, 0, 2)
	for _, record := range records {
		if len(servers) == 2 {
			break
		}
		servers = append(servers, record.Host)
	}
	return servers, nil
}

// lookupAuthoritative asks one name server directly. A CNAME without addresses
// is reported as the target name with no error.
func lookupAuthoritative(ctx context.Context, server, host string) ([]string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, authoritativeLookupTimeout)
	defer cancel()
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(strings.TrimSuffix(server, "."), "53"))
		},
	}
	addrs, err := resolver.LookupHost(ctx, host+".")
	if err == nil {
		return addrs, "", nil
	}
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) || !dnsErr.IsNotFound {
		return nil, "", err
	}
	cname, cnameErr := resolver.LookupCNAME(ctx, host+".")
	if cnameErr == nil && normalizeDomain(cname) != normalizeDomain(host) {
		return nil, cname, nil
	}
	return nil, "", err
}
