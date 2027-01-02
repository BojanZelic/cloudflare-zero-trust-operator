package cfcollections_test

import (
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("AccessPolicy", Label("AccessPolicy"), func() {
	Context("AccessPolicy test", func() {
		It("should be able to determine equality", func() {
			first := cftypes.AccessPolicy{
				Name:       "test",
				Precedence: 1,
				Include: []interface{}{
					map[string]interface{}{
						"email": map[string]interface{}{
							"email": "test@test.com",
						},
					},
				},
			}

			second := cftypes.AccessPolicy{
				Name:       "test",
				Precedence: 1,
				Include: []interface{}{
					cfapi.NewAccessGroupEmail("test@test.com"),
				},
			}

			Expect(cfcollections.AccessPoliciesEqual(&first, &second)).To(BeTrue())
		})

		It("should compare optional policy fields safely", func() {
			tTrue := true
			tFalse := false
			dur12 := "12h"
			dur24 := "24h"
			prompt := "Enter reason"
			empty := ""

			base := cftypes.AccessPolicy{
				Name:     "test",
				Decision: "allow",
				Include: []interface{}{
					cfapi.NewAccessGroupEmail("test@test.com"),
				},
			}

			withCFDefaults := base
			withCFDefaults.IsolationRequired = &tFalse
			withCFDefaults.PurposeJustificationRequired = &tFalse
			withCFDefaults.ApprovalRequired = &tFalse
			withCFDefaults.PurposeJustificationPrompt = &empty
			withCFDefaults.SessionDuration = &dur24
			Expect(cfcollections.AccessPolicyContentEqual(&base, &withCFDefaults)).To(BeTrue())

			withDur12 := base
			withDur12.SessionDuration = &dur12
			Expect(cfcollections.AccessPolicyContentEqual(&withDur12, &withCFDefaults)).To(BeFalse())

			withIsolation := base
			withIsolation.IsolationRequired = &tTrue
			Expect(cfcollections.AccessPolicyContentEqual(&base, &withIsolation)).To(BeFalse())

			withApproval := base
			withApproval.ApprovalRequired = &tTrue
			Expect(cfcollections.AccessPolicyContentEqual(&base, &withApproval)).To(BeFalse())

			withJustification := base
			withJustification.PurposeJustificationRequired = &tTrue
			Expect(cfcollections.AccessPolicyContentEqual(&base, &withJustification)).To(BeFalse())

			withPrompt := base
			withPrompt.PurposeJustificationPrompt = &prompt
			Expect(cfcollections.AccessPolicyContentEqual(&base, &withPrompt)).To(BeFalse())
		})
	})
	Context("AccessPolicyCollection test", func() {
		It("Should be able to find a policy by name", func() {
			aps := cfcollections.AccessPolicyCollection{
				{ID: "1", Name: "first"},
				{ID: "2", Name: "second"},
			}
			Expect(aps.GetByName("second")).ToNot(BeNil())
			Expect(aps.GetByName("second").ID).To(Equal("2"))
			Expect(aps.GetByName("missing")).To(BeNil())
		})

		It("Should be able to sort by precidence", func() {
			aps := cfcollections.AccessPolicyCollection{
				{
					Name:       "test4",
					Precedence: 4,
				},
				{
					Name:       "test3",
					Precedence: 3,
				},
				{
					Name:       "test2",
					Precedence: 2,
				},
				{
					Name:       "test1",
					Precedence: 1,
				},
				{
					Name:       "test5",
					Precedence: 5,
				},
			}

			aps.SortByPrecidence()

			prevAP := cftypes.AccessPolicy{Precedence: 0}
			for _, ap := range aps {
				Expect(ap.Precedence > prevAP.Precedence).To(BeTrue())
				prevAP = ap
			}
		})
	})
})
