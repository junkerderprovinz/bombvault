package errcode

// RuleCodes lists the code of every rule, for tests.
func RuleCodes() []string {
	var out []string
	for _, r := range rules {
		out = append(out, r.code)
	}
	return out
}
