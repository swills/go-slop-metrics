package verbositytestincluded

func verboseTest(value bool) bool {
	if value == true { // want "boolean-comparison: comparison to a boolean literal is redundant"
		return true
	}

	return false
}
