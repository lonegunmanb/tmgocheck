package testfile

var productionCache = map[string]int{} // want `unbounded package-level map cache productionCache`

func putProductionCache(k string, v int) {
	productionCache[k] = v
}

var testOnlyCache = map[string]int{}
