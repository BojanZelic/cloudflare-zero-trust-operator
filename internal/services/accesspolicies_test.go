package services_test

import (
	"context"
	"testing"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/services"
	"github.com/go-logr/logr"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestServices(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Services Suite")
}

var _ = Describe("AccessPolicyService", func() {
	var (
		ctx    context.Context
		scheme *runtime.Scheme
	)

	BeforeEach(func() {
		ctx = context.Background()
		scheme = runtime.NewScheme()
		Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())
	})

	It("resolves same-namespace, cross-namespace, external value, and inline refs without mutating input", func() {
		sameNSPolicy := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: "same-ns-policy", Namespace: "app-ns"},
			Spec:       v1alpha1.CloudflareAccessReusablePolicySpec{Name: "same"},
			Status:     v1alpha1.CloudflareAccessReusablePolicyStatus{AccessPolicyID: "cf-pol-same"},
		}
		crossNSPolicy := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: "cross-ns-policy", Namespace: "shared-ns"},
			Spec:       v1alpha1.CloudflareAccessReusablePolicySpec{Name: "cross"},
			Status:     v1alpha1.CloudflareAccessReusablePolicyStatus{AccessPolicyID: "cf-pol-cross"},
		}
		group := &v1alpha1.CloudflareAccessGroup{
			ObjectMeta: metav1.ObjectMeta{Name: "devs", Namespace: "app-ns"},
			Spec:       v1alpha1.CloudflareAccessGroupSpec{Name: "devs"},
			Status:     v1alpha1.CloudflareAccessGroupStatus{AccessGroupID: "cf-group-1"},
		}
		token := &v1alpha1.CloudflareServiceToken{
			ObjectMeta: metav1.ObjectMeta{Name: "ci-token", Namespace: "app-ns"},
			Spec:       v1alpha1.CloudflareServiceTokenSpec{Name: "ci"},
			Status:     v1alpha1.CloudflareServiceTokenStatus{ServiceTokenID: "cf-token-1"},
		}

		c := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(sameNSPolicy, crossNSPolicy, group, token).
			Build()

		svc := &services.AccessPolicyService{Client: c, Log: logr.Discard()}

		input := v1alpha1.CloudflareAccessPolicyList{
			{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "same-ns-policy"}},
			{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "cross-ns-policy", Namespace: "shared-ns"}},
			{Value: "cf-external-id"},
			{
				Name:     "inline",
				Decision: "allow",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{
						AccessGroups: []v1alpha1.AccessGroup{
							{ValueFrom: &v1alpha1.AccessGroupReference{Name: "devs", Namespace: "app-ns"}},
						},
						ServiceToken: []v1alpha1.ServiceToken{
							{ValueFrom: &v1alpha1.ServiceTokenReference{Name: "ci-token", Namespace: "app-ns"}},
						},
					},
				},
			},
		}

		resolved, err := svc.PopulateApplicationPolicyReferences(ctx, "app-ns", input)
		Expect(err).ToNot(HaveOccurred())
		Expect(resolved).To(HaveLen(4))
		Expect(resolved[0].Value).To(Equal("cf-pol-same"))
		Expect(resolved[1].Value).To(Equal("cf-pol-cross"))
		Expect(resolved[2].Value).To(Equal("cf-external-id"))
		Expect(resolved[3].Include[0].AccessGroups[0].Value).To(Equal("cf-group-1"))
		Expect(resolved[3].Include[0].ServiceToken[0].Value).To(Equal("cf-token-1"))

		// Verify input slice was not mutated.
		Expect(input[0].Value).To(BeEmpty())
		Expect(input[1].Value).To(BeEmpty())
		Expect(input[3].Include[0].AccessGroups[0].Value).To(BeEmpty())
		Expect(input[3].Include[0].ServiceToken[0].Value).To(BeEmpty())
	})

	It("returns an error when a referenced reusable policy is missing", func() {
		c := fake.NewClientBuilder().WithScheme(scheme).Build()
		svc := &services.AccessPolicyService{Client: c, Log: logr.Discard()}

		input := v1alpha1.CloudflareAccessPolicyList{
			{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "missing-policy"}},
		}

		_, err := svc.PopulateApplicationPolicyReferences(ctx, "app-ns", input)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("unable to reference CloudflareAccessReusablePolicy"))
	})

	It("returns an error when a referenced reusable policy is not ready yet", func() {
		unready := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: "unready-policy", Namespace: "app-ns"},
			Spec:       v1alpha1.CloudflareAccessReusablePolicySpec{Name: "unready"},
		}
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(unready).Build()
		svc := &services.AccessPolicyService{Client: c, Log: logr.Discard()}

		input := v1alpha1.CloudflareAccessPolicyList{
			{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "unready-policy"}},
		}

		_, err := svc.PopulateApplicationPolicyReferences(ctx, "app-ns", input)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not ready yet"))
	})
})
