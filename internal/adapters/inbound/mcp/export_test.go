package mcp

// SetSpecificationCap lowers the get_specification cap for a test and returns the restore.
func SetSpecificationCap(n int) func() {
	prev := maxSpecificationText
	maxSpecificationText = n
	return func() { maxSpecificationText = prev }
}
