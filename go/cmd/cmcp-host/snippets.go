package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func nginxSnippet(state, fcgi, listen, base, name string) string {
	return fmt.Sprintf(`# cmcp-host behind nginx. Start the app first:
#   cmcp-host --mode fcgi --listen %[2]s --root /path/to/content --origin https://%[4]s --base %[5]s
# TLS: the certificate made by "cmcp-host tls" (trust %[1]s/ca.pem in the client under test).
# Put this server block in a file included from the http { } block of nginx.conf.
server {
    listen %[3]s ssl;
    server_name %[4]s;

    ssl_certificate     %[1]s/server.pem;
    ssl_certificate_key %[1]s/server.key;

    location %[5]s/ {
        # REQUEST_URI, REQUEST_METHOD, QUERY_STRING ... (the stock fastcgi_params file shipped with nginx)
        include fastcgi_params;
        fastcgi_param HTTPS on;
        fastcgi_pass %[6]s;
        # Range, If-None-Match, If-Range arrive as HTTP_* variables; the app answers 206/304 itself.
        # Do not buffer: the slow/truncated faults must reach the client as they are produced.
        fastcgi_buffering off;
        fastcgi_read_timeout 150s;
    }
}
`, state, fcgi, listen, name, normBase(base), fcgiPass(fcgi))
}

func fcgiPass(listen string) string {
	if strings.HasPrefix(listen, "unix:") {
		return listen
	}
	return listen
}

func caddySnippet(state, fcgi, listen, base, name string) string {
	return fmt.Sprintf(`# cmcp-host behind Caddy v2 (Caddyfile). Start the app first, one of:
#   cmcp-host --mode fcgi --listen %[2]s --root /path/to/content --origin https://%[3]s --base %[4]s
#   cmcp-host --mode http --listen 127.0.0.1:4480 --root /path/to/content --origin https://%[3]s --base %[4]s
# Trust %[1]s/ca.pem in the client under test (or use "tls internal" and Caddy's own root CA instead).
%[3]s {
    tls %[1]s/server.pem %[1]s/server.key

    handle %[4]s/* {
        # FastCGI variant: Caddy sets REQUEST_URI and the HTTP_* variables for the app
        reverse_proxy %[5]s {
            transport fastcgi
            flush_interval -1
        }
    }

    # Plain-HTTP variant (use instead of the block above):
    # handle %[4]s/* {
    #     reverse_proxy 127.0.0.1:4480 { flush_interval -1 }
    # }
}
`, state, fcgi, name, normBase(base), caddyUpstream(fcgi))
}

func caddyUpstream(l string) string {
	if p, ok := strings.CutPrefix(l, "unix:"); ok {
		return "unix/" + p
	}
	return l
}

func cmdSnippets(args []string, out io.Writer) error {
	fs := newFlagSet("snippets")
	state := fs.String("state", defaultStateDir(), "state directory holding the generated certificate")
	fcgi := fs.String("fcgi", "127.0.0.1:9000", "where the app listens in fcgi mode (host:port or unix:/path)")
	listen := fs.String("listen", "127.0.0.1:8443", "the front server's TLS listen address")
	base := fs.String("base", "/cmcp/v1", "base path")
	name := fs.String("name", "localhost:8443", "front server name and origin host")
	write := fs.String("write", "", "write nginx.conf and Caddyfile into this directory instead of printing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st := absOrSelf(*state)
	n, c := nginxSnippet(st, *fcgi, *listen, *base, *name), caddySnippet(st, *fcgi, *listen, *base, *name)
	if *write != "" {
		if err := os.MkdirAll(*write, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(*write, "nginx.conf"), []byte(n), 0o644); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(*write, "Caddyfile"), []byte(c), 0o644)
	}
	fmt.Fprintf(out, "### nginx\n%s\n### Caddyfile\n%s", n, c)
	return nil
}
