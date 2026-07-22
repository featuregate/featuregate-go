package featuregate

import "fmt"

func snapshotResponse(version string, checkout bool) string {
	return fmt.Sprintf(`{"snapshot":{"version":%q,"flags":[{"key":"checkout","type":"boolean","killSwitch":{"active":false},"defaultValue":%t,"rules":[]}]}}`, version, checkout)
}
