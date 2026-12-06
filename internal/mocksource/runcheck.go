package mocksource

import "fmt"

// VerifyRuns cross-checks the status run number against per-template fetch
// numbers and, when previousMax is known (from a prior manifest), enforces
// that the new run strictly advances the run counter.
func VerifyRuns(statusRun int64, fetchRuns []int64, previousMax int64) (RunCheck, error) {
	rc := RunCheck{StatusRunNo: statusRun, Monotonic: true}
	if len(fetchRuns) == 0 {
		return rc, fmt.Errorf("no template fetches recorded")
	}
	rc.MinFetchNo, rc.MaxFetchNo = fetchRuns[0], fetchRuns[0]
	prev := statusRun
	for _, n := range fetchRuns {
		if n < 1 {
			return rc, fmt.Errorf("fetch run_no %d is not positive", n)
		}
		if n < rc.MinFetchNo {
			rc.MinFetchNo = n
		}
		if n > rc.MaxFetchNo {
			rc.MaxFetchNo = n
		}
		if n <= prev {
			rc.Monotonic = false
		}
		prev = n
	}
	if previousMax > 0 && rc.MaxFetchNo <= previousMax {
		rc.Monotonic = false
		return rc, fmt.Errorf("run number did not advance: max %d <= previous %d", rc.MaxFetchNo, previousMax)
	}
	if !rc.Monotonic {
		return rc, fmt.Errorf("run numbers are not strictly increasing: %s", rc)
	}
	return rc, nil
}
