package erosiontestincluded

func complexTest(value bool) { // want "complexTest has cyclomatic complexity 2"
	if value {
		return
	}
}
