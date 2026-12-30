package provider

var ProxyPath = "/default"

func URL() string {
	return "file://" + ProxyPath // want "file URL"
}

var internalPath = "/default"

func InternalURL() string {
	return "file://" + internalPath
}
