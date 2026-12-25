package deploy

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
)

func TestPublicDialerNeverAsksTheSystemResolverForAnUnpublishedName(t *testing.T) {
	notFound := &net.DNSError{Err: "no such host", IsNotFound: true}
	timeout := &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	tests := []struct {
		name      string
		nsErr     error
		addrs     []string
		cname     string
		lookupErr error
		wantDials []string
		wantErr   error
	}{
		{name: "not published yet", lookupErr: notFound, wantErr: errNameNotPublished},
		{name: "published", addrs: []string{"192.0.2.10"}, wantDials: []string{"192.0.2.10:443"}},
		{name: "points at another zone", cname: "app.example.net.", wantDials: []string{"new.example.com:443"}},
		{name: "name servers unreachable", lookupErr: timeout, wantDials: []string{"new.example.com:443"}},
		{name: "no name servers known", nsErr: timeout, wantDials: []string{"new.example.com:443"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SMOKE_DNS_RESOLVER", "")
			var dials []string
			d := &publicDialer{
				nameServers: func(_ context.Context, zone string) ([]string, error) {
					if zone == "new.example.com" {
						t.Error("asked the system resolver about the new name itself")
					}
					if zone != "example.com" {
						return nil, notFound
					}
					return []string{"ns1.example.com."}, tt.nsErr
				},
				authoritative: func(context.Context, string, string) ([]string, string, error) {
					return tt.addrs, tt.cname, tt.lookupErr
				},
				dial: func(_ context.Context, _, address string) (net.Conn, error) {
					dials = append(dials, address)
					client, server := net.Pipe()
					_ = server.Close()
					return client, nil
				},
			}
			_, err := d.DialContext(context.Background(), "tcp", "new.example.com:443")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(dials, tt.wantDials) {
				t.Fatalf("dials = %v, want %v", dials, tt.wantDials)
			}
		})
	}
}

func TestPublicDialerUsesThePinnedResolverAndSkipsLocalAddresses(t *testing.T) {
	for _, tt := range []struct{ pin, address string }{
		{"1.1.1.1", "new.example.com:443"},
		{"", "127.0.0.1:8080"},
		{"", "app.localhost:8080"},
	} {
		t.Setenv("SMOKE_DNS_RESOLVER", tt.pin)
		dialed := ""
		d := &publicDialer{
			nameServers: func(context.Context, string) ([]string, error) {
				t.Errorf("%s: looked up name servers", tt.address)
				return nil, nil
			},
			dial: func(_ context.Context, _, address string) (net.Conn, error) {
				dialed = address
				return nil, nil
			},
		}
		if _, err := d.DialContext(context.Background(), "tcp", tt.address); err != nil || dialed != tt.address {
			t.Errorf("dialed %q, err %v, want %q", dialed, err, tt.address)
		}
	}
}

func TestPublicDialerTriesTheNextAddress(t *testing.T) {
	t.Setenv("SMOKE_DNS_RESOLVER", "")
	refused := errors.New("refused")
	var dials []string
	d := &publicDialer{
		nameServers: func(context.Context, string) ([]string, error) { return []string{"ns1.example.com."}, nil },
		authoritative: func(context.Context, string, string) ([]string, string, error) {
			return []string{"2001:db8::1", "192.0.2.10"}, "", nil
		},
		dial: func(_ context.Context, _, address string) (net.Conn, error) {
			dials = append(dials, address)
			if len(dials) == 1 {
				return nil, refused
			}
			return nil, nil
		},
	}
	if _, err := d.DialContext(context.Background(), "tcp", "app.example.com:443"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"192.0.2.10:443", "[2001:db8::1]:443"}; !reflect.DeepEqual(dials, want) {
		t.Fatalf("dials = %v, want %v", dials, want)
	}
}
