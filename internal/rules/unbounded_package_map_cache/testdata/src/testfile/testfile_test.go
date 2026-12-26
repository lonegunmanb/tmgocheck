package testfile

func putTestOnlyCache(k string, v int) {
	testOnlyCache[k] = v
}

func cleanupInTest(k string) {
	delete(productionCache, k)
}
