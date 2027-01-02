package v1alpha1_test

import (
	"github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/types"
)

var _ = Describe("CloudflareAccessReusablePolicy", Label("CloudflareAccessReusablePolicy"), func() {
	It("exports rules and optional fields with default decision to Cloudflare", func() {
		sessionDuration := "12h"
		isolationRequired := true
		purposeJustificationRequired := true
		purposeJustificationPrompt := "Why do you need access?"
		approvalRequired := false

		policy := &v1alpha1.CloudflareAccessReusablePolicy{
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name: "corp-policy",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{
						EmailDomains: []string{"example.com"},
					},
				},
				Require: []v1alpha1.CloudFlareAccessGroupRule{
					{
						Emails: []string{"admin@example.com"},
					},
				},
				Exclude: []v1alpha1.CloudFlareAccessGroupRule{
					{
						Country: []string{"XX"},
					},
				},
				SessionDuration:              &sessionDuration,
				IsolationRequired:            &isolationRequired,
				PurposeJustificationRequired: &purposeJustificationRequired,
				PurposeJustificationPrompt:   &purposeJustificationPrompt,
				ApprovalRequired:             &approvalRequired,
			},
		}
		policy.Status.AccessPolicyID = "policy-123"

		cfPolicy := policy.ToCloudflare()
		Expect(cfPolicy.ID).To(Equal("policy-123"))
		Expect(cfPolicy.Name).To(Equal("corp-policy"))
		Expect(cfPolicy.Decision).To(Equal("allow"))
		Expect(cfPolicy.Reusable).To(BeTrue())
		Expect(cfPolicy.Include).To(Equal([]interface{}{cfapi.NewAccessGroupEmailDomains("example.com")}))
		Expect(cfPolicy.Require).To(Equal([]interface{}{cfapi.NewAccessGroupEmail("admin@example.com")}))
		Expect(cfPolicy.Exclude).To(Equal([]interface{}{cfapi.NewAccessGroupGeo("XX")}))
		Expect(cfPolicy.SessionDuration).To(Equal(&sessionDuration))
		Expect(cfPolicy.IsolationRequired).To(Equal(&isolationRequired))
		Expect(cfPolicy.PurposeJustificationRequired).To(Equal(&purposeJustificationRequired))
		Expect(cfPolicy.PurposeJustificationPrompt).To(Equal(&purposeJustificationPrompt))
		Expect(cfPolicy.ApprovalRequired).To(Equal(&approvalRequired))
	})

	It("supports mixed inline and referenced policies in order", func() {
		list := v1alpha1.CloudflareAccessPolicyList{
			{
				Name:     "inline-bypass",
				Decision: "bypass",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{IPRanges: []string{"10.0.0.0/8"}},
				},
			},
			{
				Value: "external-policy-id",
			},
			{
				ValueFrom: &v1alpha1.AccessReusablePolicyReference{
					Name: "shared-policy",
				},
				Value: "resolved-policy-id",
			},
		}

		Expect(list[0].IsReference()).To(BeFalse())
		Expect(list[1].IsReference()).To(BeTrue())
		Expect(list[2].IsReference()).To(BeTrue())
		Expect(list.HasReferences()).To(BeTrue())

		cfList := list.ToCloudflare()
		Expect(cfList).To(HaveLen(3))
		Expect(cfList[0].Referenced).To(BeFalse())
		Expect(cfList[0].Name).To(Equal("inline-bypass"))
		Expect(cfList[0].Precedence).To(Equal(1))

		Expect(cfList[1].Referenced).To(BeTrue())
		Expect(cfList[1].Reusable).To(BeTrue())
		Expect(cfList[1].ID).To(Equal("external-policy-id"))
		Expect(cfList[1].Precedence).To(Equal(2))

		Expect(cfList[2].Referenced).To(BeTrue())
		Expect(cfList[2].Reusable).To(BeTrue())
		Expect(cfList[2].ID).To(Equal("resolved-policy-id"))
		Expect(cfList[2].Precedence).To(Equal(3))
	})

	It("reports HasReferences false when only inline policies exist", func() {
		list := v1alpha1.CloudflareAccessPolicyList{
			{
				Name:     "inline-allow",
				Decision: "allow",
			},
		}
		Expect(list.HasReferences()).To(BeFalse())
	})

	It("resolves AccessReusablePolicyReference namespace defaulting", func() {
		sameNS := &v1alpha1.AccessReusablePolicyReference{Name: "shared"}
		Expect(sameNS.ToNamespacedName("app-ns")).To(Equal(types.NamespacedName{
			Namespace: "app-ns",
			Name:      "shared",
		}))

		crossNS := &v1alpha1.AccessReusablePolicyReference{Name: "shared", Namespace: "security"}
		Expect(crossNS.ToNamespacedName("app-ns")).To(Equal(types.NamespacedName{
			Namespace: "security",
			Name:      "shared",
		}))
	})

	It("validates inline and referenced CloudflareAccessPolicy entries", func() {
		validInline := v1alpha1.CloudflareAccessPolicy{
			Name:     "inline",
			Decision: "allow",
			Include:  []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"a@example.com"}}},
		}
		validValue := v1alpha1.CloudflareAccessPolicy{Value: "policy-uuid"}
		validValueFrom := v1alpha1.CloudflareAccessPolicy{
			ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "shared"},
		}

		Expect(validInline.Validate()).To(Succeed())
		Expect(validValue.Validate()).To(Succeed())
		Expect(validValueFrom.Validate()).To(Succeed())
		Expect(v1alpha1.CloudflareAccessPolicyList{validInline, validValue, validValueFrom}.Validate()).To(Succeed())

		Expect((v1alpha1.CloudflareAccessPolicy{
			Value:     "policy-uuid",
			ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "shared"},
		}).Validate()).To(MatchError(ContainSubstring("mutually exclusive")))

		Expect((v1alpha1.CloudflareAccessPolicy{
			ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "shared"},
			Name:      "inline",
			Decision:  "allow",
		}).Validate()).To(MatchError(ContainSubstring("cannot be set when value or valueFrom is specified")))

		Expect((v1alpha1.CloudflareAccessPolicy{
			Value:   "policy-uuid",
			Include: []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"a@example.com"}}},
		}).Validate()).To(MatchError(ContainSubstring("cannot be set when value or valueFrom is specified")))

		Expect((v1alpha1.CloudflareAccessPolicy{
			ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: ""},
		}).Validate()).To(MatchError(ContainSubstring("valueFrom.name")))

		Expect((v1alpha1.CloudflareAccessPolicy{}).Validate()).To(MatchError(ContainSubstring("either value/valueFrom or both name and decision")))

		err := (v1alpha1.CloudflareAccessPolicyList{validInline, {}}).Validate()
		Expect(err).To(MatchError(ContainSubstring("spec.policies[1]")))
	})
})
