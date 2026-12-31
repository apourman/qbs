package machine

import "time"

// Patience is how long a test waits at most for what has to come. It is the one place that
// says so. An idle computer needs a fraction of it, and a busy one, or GitHub's Windows
// machine, many times what an idle one does.
const Patience = time.Minute

// Until looks again and again whether yes, and returns false when Patience ran out first.
func Until(yes func() bool) bool {
	for began := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if yes() {
			return true
		}
		if time.Since(began) > Patience {
			return false
		}
	}
}
