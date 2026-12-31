package consumer

import "pkgfact/provider"

func configure(path string) string {
	provider.ProxyPath = path
	return provider.URL()
}
