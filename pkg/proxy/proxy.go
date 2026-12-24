// Package proxy provides a process-local forward proxy. HTTPS stays end-to-end TLS.
package proxy

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"time"

	"spiderbrowser/pkg/adblock"
)

type Proxy struct {
	Address string
	server  *http.Server
	cancel  context.CancelFunc
}

func Start(filter *adblock.Filter) (*Proxy, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	// No upstream proxy from the environment: never route back to ourselves.
	forward := &httputil.ReverseProxy{
		Transport: &http.Transport{MaxIdleConnsPerHost: 8, IdleConnTimeout: 45 * time.Second, ResponseHeaderTimeout: 60 * time.Second, DisableCompression: true},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.Host = r.In.URL.Host
			r.Out.Header.Del("Proxy-Connection")
		},
	}
	handle := func(w http.ResponseWriter, r *http.Request) {
		connect := r.Method == http.MethodConnect
		target := r.URL.String()
		if connect {
			target = r.Host
		} else if r.URL.Scheme != "http" || r.URL.Host == "" || r.URL.User != nil {
			http.Error(w, "Expected an HTTP proxy request", 400)
			return
		}
		if target == ln.Addr().String() || r.URL.Host == ln.Addr().String() {
			http.Error(w, "Proxy loop", 400)
			return
		}
		if filter.Block(target, connect) {
			http.Error(w, "Blocked by SpiderBrowser", 403)
			return
		}
		if !connect {
			forward.ServeHTTP(w, r)
			return
		}
		tunnel(ctx, w, r)
	}
	srv := &http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Print(err)
		}
	}()
	return &Proxy{ln.Addr().String(), srv, cancel}, nil
}

// A CONNECT tunnel forwards opaque bytes, including bytes already buffered by net/http.
func tunnel(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host == "" || port == "" {
		http.Error(w, "Invalid authority", 400)
		return
	}
	d := net.Dialer{Timeout: 15 * time.Second}
	remote, err := d.DialContext(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, "Could not connect", 502)
		return
	}
	defer remote.Close()
	client, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close(); remote.Close() })
	defer stop()
	if _, err = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil || buf.Flush() != nil {
		return
	}
	go func() {
		io.Copy(remote, buf.Reader)
		if c, ok := remote.(*net.TCPConn); ok {
			c.CloseWrite()
		}
	}()
	io.Copy(client, remote)
}

func (p *Proxy) Close() { p.cancel(); p.server.Close() }
