package stotypes

import "strings"

// Converts legacy text reports into issues, omitting the completion summary.
func IntegrityIssuesFromLegacyReport(report string) []IntegrityVerificationIssue {
	issues := []IntegrityVerificationIssue{}
	for _, line := range strings.Split(report, "\n") {
		if line == "" || (strings.HasPrefix(line, "Completed with ") && strings.HasSuffix(line, " error(s)")) {
			continue
		}

		issue := IntegrityVerificationIssue{Problem: line}
		parts := strings.SplitN(line, " ", 3)
		if len(parts) == 3 && parts[0] == "blob" {
			if ref, err := BlobRefFromHex(strings.TrimSuffix(parts[1], ":")); err == nil {
				issue.Blob = ref
				issue.Problem = strings.TrimPrefix(parts[2], ": ")
			}
		}
		issues = append(issues, issue)
	}
	return issues
}
