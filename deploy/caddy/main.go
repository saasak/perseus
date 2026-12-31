// The same entry point as Caddy's standard build with Perseus ingress modules.
package main

import (
	"os"
	_ "time/tzdata"

	caddycmd "github.com/caddyserver/caddy/v2/cmd"
	_ "github.com/caddyserver/caddy/v2/modules/standard"

	_ "github.com/caddy-dns/cloudflare"
	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/certmagic"
	"github.com/unlabs-dev/caddy-uncloud/storage"
)

func main() { caddycmd.Main() }

// Some clusters predate storage uncloud. Keep their TLS assets in place.
func iamStorage(ctx caddy.Context) (certmagic.Storage, error) {
	if s, ok := ctx.Storage().(*storage.Storage); ok {
		return s, nil
	}
	if os.Getenv("PK_TEST_FILE_STORAGE") == "1" {
		return ctx.Storage(), nil
	}
	s := new(storage.Storage)
	if err := s.Provision(ctx); err != nil {
		return nil, err
	}
	ctx.OnCancel(func() { _ = s.Cleanup() })
	return s, nil
}
