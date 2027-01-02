package cfcollections

import (
	"sort"
	"strings"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
)

type AccessPolicyCollection []cftypes.AccessPolicy

func (c AccessPolicyCollection) Len() int { return len(c) }

func (c AccessPolicyCollection) SortByPrecidence() {
	sort.Slice(c, func(i, j int) bool {
		return c[i].Precedence < c[j].Precedence
	})
}

func (c AccessPolicyCollection) GetByName(name string) *cftypes.AccessPolicy {
	for i := range c {
		if c[i].Name == name {
			return &c[i]
		}
	}

	return nil
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}

	return strings.TrimSpace(*s)
}

func AccessPolicyContentEqual(first *cftypes.AccessPolicy, second *cftypes.AccessPolicy) bool {
	if first == nil && second == nil {
		return true
	}

	if first == nil || second == nil {
		return false
	}

	if first.Name != second.Name {
		return false
	}

	if first.Decision != "" && second.Decision != "" && first.Decision != second.Decision {
		return false
	}

	if boolValue(first.IsolationRequired) != boolValue(second.IsolationRequired) {
		return false
	}

	if boolValue(first.PurposeJustificationRequired) != boolValue(second.PurposeJustificationRequired) {
		return false
	}

	if boolValue(first.ApprovalRequired) != boolValue(second.ApprovalRequired) {
		return false
	}

	if stringValue(first.PurposeJustificationPrompt) != stringValue(second.PurposeJustificationPrompt) {
		return false
	}

	durA := stringValue(first.SessionDuration)
	durB := stringValue(second.SessionDuration)
	if durA != "" && durB != "" && durA != durB {
		return false
	}

	return ruleSlicesEqual(first.Include, second.Include) &&
		ruleSlicesEqual(first.Exclude, second.Exclude) &&
		ruleSlicesEqual(first.Require, second.Require)
}

func AccessPoliciesEqual(first *cftypes.AccessPolicy, second *cftypes.AccessPolicy) bool {
	if first == nil && second == nil {
		return true
	}

	if first == nil || second == nil {
		return false
	}

	if first.Precedence != second.Precedence {
		return false
	}

	return AccessPolicyContentEqual(first, second)
}
