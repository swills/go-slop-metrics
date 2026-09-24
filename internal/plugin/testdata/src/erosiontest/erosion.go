package sample

func simple() {}

func branch(value bool) { // want "branch has cyclomatic complexity 2"
	if value {
		return
	}
}
