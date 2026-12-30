package pkginit

var root = "/default"
var defaultURL = "file://" + root

func Configure(p string) {
	root = p
}

func Current() string {
	return "file://" + root // want "file URL"
}

var badRoot = "C:/cache"
var badDefaultURL = "file://" + badRoot // want "file URL"
