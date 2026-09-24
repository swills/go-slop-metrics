package verbositytest

func verbose(value bool) bool {
	if value == true { // want "boolean-comparison: comparison to a boolean literal is redundant"
		return true
	}

	return false
}

func dependenciesReady(first, second, third *int) {
	// want +1 "repeated-nil-guards: combine adjacent nil guards that return the same result"
	if first == nil {
		return
	}
	if second == nil {
		return
	}
	if third == nil {
		return
	}
}
