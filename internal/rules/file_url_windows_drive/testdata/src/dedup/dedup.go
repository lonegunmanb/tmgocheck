package dedup

func urls(cache, proxy string) (string, string) {
	return "file://" + cache, "file://" + proxy // want "file URL" "file URL"
}

func nested(path string) string {
	return "file://" + (path + "/index") // want "file URL"
}
