package extras

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Lookup uses the system resolver for one record type.
func Lookup(ctx context.Context, name, kind string) ([]string, error) {
	r := net.DefaultResolver
	var out []string
	switch strings.ToUpper(kind) {
	case "A", "AAAA", "IP":
		network := map[string]string{"A": "ip4", "AAAA": "ip6", "IP": "ip"}[strings.ToUpper(kind)]
		ips, err := r.LookupIP(ctx, network, name)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			out = append(out, ip.String())
		}
	case "CNAME":
		v, err := r.LookupCNAME(ctx, name)
		if err != nil {
			return nil, err
		}
		out = []string{v}
	case "PTR":
		return r.LookupAddr(ctx, name)
	case "TXT":
		return r.LookupTXT(ctx, name)
	case "MX":
		mx, err := r.LookupMX(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, m := range mx {
			out = append(out, fmt.Sprintf("%d %s", m.Pref, m.Host))
		}
	case "NS":
		ns, err := r.LookupNS(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, n := range ns {
			out = append(out, n.Host)
		}
	default:
		return nil, fmt.Errorf("unsupported record type %q", kind)
	}
	return out, nil
}

// HTTPOptions configures a GET or HEAD request. Timeout defaults to 30 seconds.
type HTTPOptions struct {
	Head, IncludeHeaders bool
	Headers              http.Header
	Timeout              time.Duration
}

func Fetch(ctx context.Context, dst io.Writer, address string, o HTTPOptions) error {
	method := "GET"
	if o.Head {
		method = "HEAD"
	}
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return err
	}
	if o.Headers != nil {
		req.Header = o.Headers.Clone()
	}
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	client := http.Client{Timeout: o.Timeout}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if o.Head || o.IncludeHeaders {
		if _, err = fmt.Fprintf(dst, "%s %s\r\n", res.Proto, res.Status); err != nil {
			return err
		}
		if err := res.Header.Write(dst); err != nil {
			return err
		}
		if _, err = io.WriteString(dst, "\r\n"); err != nil {
			return err
		}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %s", res.Status)
	}
	_, err = io.Copy(dst, res.Body)
	return err
}
