package commands

import "sort"

const (
	maxReasons     = 64
	maxReasonBytes = 64
)

func validReason(reason string) bool {
	if reason == "" || len(reason) > maxReasonBytes || reason[0] < 'a' || reason[0] > 'z' {
		return false
	}
	for index := 0; index < len(reason); index++ {
		c := reason[index]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

func validReasons(reasons []string) bool {
	if len(reasons) > maxReasons {
		return false
	}
	seen := map[string]bool{}
	for _, reason := range reasons {
		if !validReason(reason) || seen[reason] {
			return false
		}
		seen[reason] = true
	}
	return true
}

func declaredReasons(declared, given []string) []string {
	allowed := map[string]bool{}
	for _, reason := range declared {
		allowed[reason] = true
	}
	kept := map[string]bool{}
	var reasons []string
	for _, reason := range given {
		if !allowed[reason] {
			return nil
		}
		if !kept[reason] {
			kept[reason] = true
			reasons = append(reasons, reason)
		}
	}
	sort.Strings(reasons)
	return reasons
}
