package multifile

func evictCrossFileCleaned(k string) {
	delete(crossFileCleaned, k)
}
