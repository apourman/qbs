package data

// writable is not asked on Windows, where qbs does not replace itself.
func writable(string) bool { return false }
