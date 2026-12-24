// The same entry point as Caddy's standard build with Perseus ingress modules.
package main

import (
	_ "time/tzdata"

	caddycmd "github.com/caddyserver/caddy/v2/cmd"
	_ "github.com/caddyserver/caddy/v2/modules/standard"

	_ "github.com/caddy-dns/cloudflare"
	_ "github.com/unlabs-dev/caddy-uncloud/storage"
)

func main() { caddycmd.Main() }
