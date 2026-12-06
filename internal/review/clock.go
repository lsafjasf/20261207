package review

import "time"

var clockNow = time.Now

func timeNow() time.Time {
	return clockNow().UTC()
}

func fixedTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}
