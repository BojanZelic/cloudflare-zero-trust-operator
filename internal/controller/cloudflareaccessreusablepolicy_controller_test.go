//go:build integration

package controller

import (
	"context"
	"fmt"
	"time"

	v1alpha1 "github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

var _ = Describe("CloudflareAccessReusablePolicy controller", Ordered, func() {
	const testNS = "reusable-policy-test"
	var (
		ctx              context.Context
		createdAppIDs    []string
		createdPolIDs    []string
		createdCRKeys    []types.NamespacedName
		createdAppKeys   []types.NamespacedName
		createdGroupKeys []types.NamespacedName
		createdTokenKeys []types.NamespacedName
		uniqueRunSuffix  string
	)

	BeforeAll(func() {
		ctx = context.Background()
		uniqueRunSuffix = fmt.Sprintf("%d", time.Now().UnixNano())
		_ = k8sClient.Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: testNS},
		})
	})

	AfterAll(func() {
		// Delete application CRs first so referenced policies can be released.
		for _, key := range createdAppKeys {
			app := &v1alpha1.CloudflareAccessApplication{}
			if err := k8sClient.Get(ctx, key, app); err == nil {
				_ = k8sClient.Delete(ctx, app)
				Eventually(func() bool {
					return k8serrors.IsNotFound(k8sClient.Get(ctx, key, &v1alpha1.CloudflareAccessApplication{}))
				}, time.Second*20, time.Second).Should(BeTrue())
			}
		}
		for _, key := range createdCRKeys {
			pol := &v1alpha1.CloudflareAccessReusablePolicy{}
			if err := k8sClient.Get(ctx, key, pol); err == nil {
				_ = k8sClient.Delete(ctx, pol)
				Eventually(func() bool {
					return k8serrors.IsNotFound(k8sClient.Get(ctx, key, &v1alpha1.CloudflareAccessReusablePolicy{}))
				}, time.Second*20, time.Second).Should(BeTrue())
			}
		}
		for _, key := range createdGroupKeys {
			grp := &v1alpha1.CloudflareAccessGroup{}
			if err := k8sClient.Get(ctx, key, grp); err == nil {
				_ = k8sClient.Delete(ctx, grp)
				Eventually(func() bool {
					return k8serrors.IsNotFound(k8sClient.Get(ctx, key, &v1alpha1.CloudflareAccessGroup{}))
				}, time.Second*20, time.Second).Should(BeTrue())
			}
		}
		for _, key := range createdTokenKeys {
			tok := &v1alpha1.CloudflareServiceToken{}
			if err := k8sClient.Get(ctx, key, tok); err == nil {
				_ = k8sClient.Delete(ctx, tok)
				Eventually(func() bool {
					return k8serrors.IsNotFound(k8sClient.Get(ctx, key, &v1alpha1.CloudflareServiceToken{}))
				}, time.Second*20, time.Second).Should(BeTrue())
			}
		}
		for _, appID := range createdAppIDs {
			_ = api.DeleteAccessApplicationWithManagedPolicies(ctx, appID, nil, false, nil)
		}
		for _, polID := range createdPolIDs {
			_ = api.DeleteAccessPolicy(ctx, polID)
		}
	})

	BeforeEach(func() {
		logOutput.Clear()
	})

	AfterEach(func() {
		Expect(logOutput.GetErrorCount()).To(Equal(0), logOutput.GetOutput())
	})

	It("should support full CRUD lifecycle for CloudflareAccessReusablePolicy", func() {
		key := types.NamespacedName{Name: "crud-policy-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, key)
		sessionDuration := "12h"

		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:      key.Name,
				Namespace: key.Namespace,
			},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:            "integration-reusable-crud-" + uniqueRunSuffix,
				Decision:        "allow",
				SessionDuration: &sessionDuration,
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{Emails: []string{"reusable-crud@cf-operator-tests.uk"}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		found := &v1alpha1.CloudflareAccessReusablePolicy{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
			g.Expect(found.Status.AccessPolicyID).ToNot(BeEmpty())
			cond := meta.FindStatusCondition(found.Status.Conditions, statusAvailable)
			g.Expect(cond).ToNot(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		}, time.Second*25, time.Second).Should(Succeed())

		policyID := found.Status.AccessPolicyID
		createdPolIDs = append(createdPolIDs, policyID)

		cfPol, err := api.GetAccessPolicy(ctx, policyID)
		Expect(err).ToNot(HaveOccurred())
		Expect(cfPol.Reusable).To(BeTrue())
		Expect(cfPol.Name).To(Equal(pol.Spec.Name))
		Expect(cfPol.SessionDuration).ToNot(BeNil())
		Expect(*cfPol.SessionDuration).To(Equal("12h"))

		By("Updating the reusable policy")
		updatedDuration := "6h"
		Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
		found.Spec.Name = "integration-reusable-crud-updated-" + uniqueRunSuffix
		found.Spec.SessionDuration = &updatedDuration
		found.Spec.Include = []v1alpha1.CloudFlareAccessGroupRule{
			{Emails: []string{"reusable-crud-updated@cf-operator-tests.uk"}},
		}
		Expect(k8sClient.Update(ctx, found)).To(Succeed())

		Eventually(func(g Gomega) {
			updated, getErr := api.GetAccessPolicy(ctx, policyID)
			g.Expect(getErr).ToNot(HaveOccurred())
			g.Expect(updated.Name).To(Equal(found.Spec.Name))
			g.Expect(updated.SessionDuration).ToNot(BeNil())
			g.Expect(*updated.SessionDuration).To(Equal("6h"))
		}, time.Second*25, time.Second).Should(Succeed())

		By("Deleting the unused reusable policy")
		Expect(k8sClient.Delete(ctx, found)).To(Succeed())
		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, key, &v1alpha1.CloudflareAccessReusablePolicy{}))
		}, time.Second*25, time.Second).Should(BeTrue())

		_, err = api.GetAccessPolicy(ctx, policyID)
		Expect(cfapi.IsNotFoundError(err)).To(BeTrue())
	})

	It("should import an existing Cloudflare reusable policy by name", func() {
		name := "integration-reusable-import-" + uniqueRunSuffix
		preCreated, err := api.CreateAccessPolicy(ctx, cftypes.AccessPolicy{
			Name:     name,
			Decision: "allow",
			Include:  []interface{}{cfapi.NewAccessGroupEmail("import@cf-operator-tests.uk")},
		})
		Expect(err).ToNot(HaveOccurred())
		createdPolIDs = append(createdPolIDs, preCreated.ID)

		key := types.NamespacedName{Name: "import-policy-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, key)
		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:      key.Name,
				Namespace: key.Namespace,
			},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     name,
				Decision: "allow",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{Emails: []string{"import@cf-operator-tests.uk"}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		Eventually(func(g Gomega) {
			found := &v1alpha1.CloudflareAccessReusablePolicy{}
			g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
			g.Expect(found.Status.AccessPolicyID).To(Equal(preCreated.ID))
		}, time.Second*25, time.Second).Should(Succeed())
	})

	It("should recreate a CloudflareAccessReusablePolicy deleted externally", func() {
		key := types.NamespacedName{Name: "recreate-policy-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, key)
		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:      key.Name,
				Namespace: key.Namespace,
			},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "integration-reusable-recreate-" + uniqueRunSuffix,
				Decision: "allow",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{Emails: []string{"recreate@cf-operator-tests.uk"}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		found := &v1alpha1.CloudflareAccessReusablePolicy{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
			g.Expect(found.Status.AccessPolicyID).ToNot(BeEmpty())
		}, time.Second*25, time.Second).Should(Succeed())

		oldID := found.Status.AccessPolicyID
		Expect(api.DeleteAccessPolicy(ctx, oldID)).To(Succeed())

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
			found.Spec.Name = "integration-reusable-recreate-2-" + uniqueRunSuffix
			g.Expect(k8sClient.Update(ctx, found)).To(Succeed())
		}, time.Second*10, time.Second).Should(Succeed())

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
			g.Expect(found.Status.AccessPolicyID).ToNot(BeEmpty())
			g.Expect(found.Status.AccessPolicyID).ToNot(Equal(oldID))
		}, time.Second*25, time.Second).Should(Succeed())
		createdPolIDs = append(createdPolIDs, found.Status.AccessPolicyID)
	})

	It("should resolve AccessGroup and ServiceToken references and handle bad refs", func() {
		groupKey := types.NamespacedName{Name: "reusable-ref-grp-" + uniqueRunSuffix, Namespace: testNS}
		group := &v1alpha1.CloudflareAccessGroup{
			ObjectMeta: metav1.ObjectMeta{Name: groupKey.Name, Namespace: groupKey.Namespace},
			Spec: v1alpha1.CloudflareAccessGroupSpec{
				Name:    "reusable-ref-group-" + uniqueRunSuffix,
				Include: []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"grp@cf-operator-tests.uk"}}},
			},
		}
		Expect(k8sClient.Create(ctx, group)).To(Succeed())
		createdGroupKeys = append(createdGroupKeys, groupKey)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, groupKey, group)).To(Succeed())
			g.Expect(group.Status.AccessGroupID).ToNot(BeEmpty())
		}, time.Second*20, time.Second).Should(Succeed())

		tokenKey := types.NamespacedName{Name: "reusable-ref-tok-" + uniqueRunSuffix, Namespace: testNS}
		token := &v1alpha1.CloudflareServiceToken{
			ObjectMeta: metav1.ObjectMeta{Name: tokenKey.Name, Namespace: tokenKey.Namespace},
			Spec:       v1alpha1.CloudflareServiceTokenSpec{Name: "reusable-ref-tok-" + uniqueRunSuffix},
		}
		Expect(k8sClient.Create(ctx, token)).To(Succeed())
		createdTokenKeys = append(createdTokenKeys, tokenKey)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, tokenKey, token)).To(Succeed())
			g.Expect(token.Status.ServiceTokenID).ToNot(BeEmpty())
		}, time.Second*20, time.Second).Should(Succeed())

		polKey := types.NamespacedName{Name: "reusable-with-refs-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, polKey)
		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: polKey.Name, Namespace: polKey.Namespace},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "integration-reusable-refs-" + uniqueRunSuffix,
				Decision: "allow",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{
						AccessGroups: []v1alpha1.AccessGroup{
							{ValueFrom: &v1alpha1.AccessGroupReference{Name: group.Name, Namespace: group.Namespace}},
						},
						ServiceToken: []v1alpha1.ServiceToken{
							{ValueFrom: &v1alpha1.ServiceTokenReference{Name: token.Name, Namespace: token.Namespace}},
						},
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		Eventually(func(g Gomega) {
			found := &v1alpha1.CloudflareAccessReusablePolicy{}
			g.Expect(k8sClient.Get(ctx, polKey, found)).To(Succeed())
			g.Expect(found.Status.AccessPolicyID).ToNot(BeEmpty())
			createdPolIDs = append(createdPolIDs, found.Status.AccessPolicyID)
			cond := meta.FindStatusCondition(found.Status.Conditions, statusAvailable)
			g.Expect(cond).ToNot(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		}, time.Second*25, time.Second).Should(Succeed())

		badKey := types.NamespacedName{Name: "reusable-bad-ref-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, badKey)
		badPol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: badKey.Name, Namespace: badKey.Namespace},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "integration-reusable-bad-ref-" + uniqueRunSuffix,
				Decision: "allow",
				Include: []v1alpha1.CloudFlareAccessGroupRule{
					{
						AccessGroups: []v1alpha1.AccessGroup{
							{ValueFrom: &v1alpha1.AccessGroupReference{Name: "missing-group", Namespace: testNS}},
						},
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, badPol)).To(Succeed())

		Eventually(func(g Gomega) {
			found := &v1alpha1.CloudflareAccessReusablePolicy{}
			g.Expect(k8sClient.Get(ctx, badKey, found)).To(Succeed())
			cond := meta.FindStatusCondition(found.Status.Conditions, statusDegrated)
			g.Expect(cond).ToNot(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal("InvalidReference"))
		}, time.Second*15, time.Second).Should(Succeed())
	})

	It("should preserve precedence and never modify or delete referenced policies when app updates or deletes", func() {
		extPolicy, err := api.CreateAccessPolicy(ctx, cftypes.AccessPolicy{
			Name:     "external-shared-" + uniqueRunSuffix,
			Decision: "allow",
			Include:  []interface{}{cfapi.NewAccessGroupEmail("ext@cf-operator-tests.uk")},
		})
		Expect(err).ToNot(HaveOccurred())
		createdPolIDs = append(createdPolIDs, extPolicy.ID)

		// Create the application BEFORE the referenced CR so we also verify the watch triggers reconciliation.
		sharedKey := types.NamespacedName{Name: "shared-pol-" + uniqueRunSuffix, Namespace: testNS}
		appKey := types.NamespacedName{Name: "app-mixed-pol-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, sharedKey)
		createdAppKeys = append(createdAppKeys, appKey)

		app := &v1alpha1.CloudflareAccessApplication{
			ObjectMeta: metav1.ObjectMeta{Name: appKey.Name, Namespace: appKey.Namespace},
			Spec: v1alpha1.CloudflareAccessApplicationSpec{
				Name:   "mixed policies app " + uniqueRunSuffix,
				Domain: "mixed-pol-" + uniqueRunSuffix + ".cf-operator-tests.uk",
				Policies: v1alpha1.CloudflareAccessPolicyList{
					{
						Name:     "inline-first",
						Decision: "bypass",
						Include:  []v1alpha1.CloudFlareAccessGroupRule{{IPRanges: []string{"10.0.0.0/8"}}},
					},
					{
						ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: sharedKey.Name},
					},
					{
						Value: extPolicy.ID,
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		// App should initially report InvalidReference because shared-pol doesn't exist yet.
		Eventually(func(g Gomega) {
			found := &v1alpha1.CloudflareAccessApplication{}
			g.Expect(k8sClient.Get(ctx, appKey, found)).To(Succeed())
			cond := meta.FindStatusCondition(found.Status.Conditions, statusDegrated)
			g.Expect(cond).ToNot(BeNil())
			g.Expect(cond.Reason).To(Equal("InvalidReference"))
		}, time.Second*20, time.Second).Should(Succeed())

		sharedPol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: sharedKey.Name, Namespace: sharedKey.Namespace},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "shared-cr-pol-" + uniqueRunSuffix,
				Decision: "allow",
				Include:  []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"shared@cf-operator-tests.uk"}}},
			},
		}
		Expect(k8sClient.Create(ctx, sharedPol)).To(Succeed())

		var sharedPolID, appID string
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, sharedKey, sharedPol)).To(Succeed())
			g.Expect(sharedPol.Status.AccessPolicyID).ToNot(BeEmpty())
			sharedPolID = sharedPol.Status.AccessPolicyID
			createdPolIDs = append(createdPolIDs, sharedPolID)

			foundApp := &v1alpha1.CloudflareAccessApplication{}
			g.Expect(k8sClient.Get(ctx, appKey, foundApp)).To(Succeed())
			g.Expect(foundApp.Status.AccessApplicationID).ToNot(BeEmpty())
			appID = foundApp.Status.AccessApplicationID
			g.Expect(foundApp.Status.ReferencedPolicyIDs).To(ConsistOf(sharedPolID, extPolicy.ID))
			g.Expect(foundApp.Status.ManagedPolicyIDs).To(HaveLen(1))

			attached, listErr := api.AccessPolicies(ctx, appID)
			g.Expect(listErr).ToNot(HaveOccurred())
			attached.SortByPrecidence()
			g.Expect(attached).To(HaveLen(3))
			g.Expect(attached[0].Name).To(Equal("inline-first"))
			g.Expect(attached[0].ID).To(Equal(foundApp.Status.ManagedPolicyIDs[0]))
			g.Expect(attached[1].ID).To(Equal(sharedPolID))
			g.Expect(attached[2].ID).To(Equal(extPolicy.ID))
		}, time.Second*35, time.Second).Should(Succeed())

		createdAppIDs = append(createdAppIDs, appID)

		By("Deleting the application must not delete referenced reusable policies even when app_count drops to 0")
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, appKey, &v1alpha1.CloudflareAccessApplication{}))
		}, time.Second*25, time.Second).Should(BeTrue())

		sharedAfter, err := api.GetAccessPolicy(ctx, sharedPolID)
		Expect(err).ToNot(HaveOccurred())
		Expect(sharedAfter.AppCount).To(Equal(int64(0)))

		extAfter, err := api.GetAccessPolicy(ctx, extPolicy.ID)
		Expect(err).ToNot(HaveOccurred())
		Expect(extAfter.AppCount).To(Equal(int64(0)))
	})

	It("should block deletion of a reusable policy while in use in Cloudflare and complete after detach", func() {
		polKey := types.NamespacedName{Name: "inuse-pol-" + uniqueRunSuffix, Namespace: testNS}
		appKey := types.NamespacedName{Name: "inuse-app-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, polKey)
		createdAppKeys = append(createdAppKeys, appKey)

		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{Name: polKey.Name, Namespace: polKey.Namespace},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "inuse-policy-" + uniqueRunSuffix,
				Decision: "allow",
				Include:  []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"inuse@cf-operator-tests.uk"}}},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		var polID string
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, polKey, pol)).To(Succeed())
			g.Expect(pol.Status.AccessPolicyID).ToNot(BeEmpty())
			polID = pol.Status.AccessPolicyID
		}, time.Second*25, time.Second).Should(Succeed())
		createdPolIDs = append(createdPolIDs, polID)

		app := &v1alpha1.CloudflareAccessApplication{
			ObjectMeta: metav1.ObjectMeta{Name: appKey.Name, Namespace: appKey.Namespace},
			Spec: v1alpha1.CloudflareAccessApplicationSpec{
				Name:   "inuse-app-" + uniqueRunSuffix,
				Domain: "inuse-" + uniqueRunSuffix + ".cf-operator-tests.uk",
				Policies: v1alpha1.CloudflareAccessPolicyList{
					{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: polKey.Name}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		Eventually(func(g Gomega) {
			cfPol, getErr := api.GetAccessPolicy(ctx, polID)
			g.Expect(getErr).ToNot(HaveOccurred())
			g.Expect(cfPol.AppCount).To(Equal(int64(1)))
		}, time.Second*30, time.Second).Should(Succeed())

		By("Requesting deletion of the in-use policy CR")
		Expect(k8sClient.Delete(ctx, pol)).To(Succeed())

		Eventually(func(g Gomega) {
			found := &v1alpha1.CloudflareAccessReusablePolicy{}
			g.Expect(k8sClient.Get(ctx, polKey, found)).To(Succeed())
			g.Expect(found.DeletionTimestamp.IsZero()).To(BeFalse())
			g.Expect(controllerutil.ContainsFinalizer(found, v1alpha1.FinalizerDeletion)).To(BeTrue())
			cond := meta.FindStatusCondition(found.Status.Conditions, statusAvailable)
			g.Expect(cond).ToNot(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal("PolicyInUse"))
		}, time.Second*25, time.Second).Should(Succeed())

		// Verify policy still exists in Cloudflare with AppCount == 1.
		cfPol, err := api.GetAccessPolicy(ctx, polID)
		Expect(err).ToNot(HaveOccurred())
		Expect(cfPol.AppCount).To(Equal(int64(1)))

		By("Deleting the application so pending policy deletion completes automatically")
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, appKey, &v1alpha1.CloudflareAccessApplication{}))
		}, time.Second*25, time.Second).Should(BeTrue())

		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, polKey, &v1alpha1.CloudflareAccessReusablePolicy{}))
		}, time.Second*30, time.Second).Should(BeTrue())

		_, err = api.GetAccessPolicy(ctx, polID)
		Expect(cfapi.IsNotFoundError(err)).To(BeTrue())
	})

	It("should allow immediate CR deletion when prevent-destroy is true even while policy is in use", func() {
		polKey := types.NamespacedName{Name: "prevent-pol-" + uniqueRunSuffix, Namespace: testNS}
		appKey := types.NamespacedName{Name: "prevent-app-" + uniqueRunSuffix, Namespace: testNS}
		createdCRKeys = append(createdCRKeys, polKey)
		createdAppKeys = append(createdAppKeys, appKey)

		pol := &v1alpha1.CloudflareAccessReusablePolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name:        polKey.Name,
				Namespace:   polKey.Namespace,
				Annotations: map[string]string{v1alpha1.AnnotationPreventDestroy: "true"},
			},
			Spec: v1alpha1.CloudflareAccessReusablePolicySpec{
				Name:     "prevent-destroy-policy-" + uniqueRunSuffix,
				Decision: "allow",
				Include:  []v1alpha1.CloudFlareAccessGroupRule{{Emails: []string{"prevent@cf-operator-tests.uk"}}},
			},
		}
		Expect(k8sClient.Create(ctx, pol)).To(Succeed())

		var polID string
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, polKey, pol)).To(Succeed())
			g.Expect(pol.Status.AccessPolicyID).ToNot(BeEmpty())
			polID = pol.Status.AccessPolicyID
		}, time.Second*25, time.Second).Should(Succeed())
		createdPolIDs = append(createdPolIDs, polID)

		app := &v1alpha1.CloudflareAccessApplication{
			ObjectMeta: metav1.ObjectMeta{Name: appKey.Name, Namespace: appKey.Namespace},
			Spec: v1alpha1.CloudflareAccessApplicationSpec{
				Name:   "prevent-app-" + uniqueRunSuffix,
				Domain: "prevent-" + uniqueRunSuffix + ".cf-operator-tests.uk",
				Policies: v1alpha1.CloudflareAccessPolicyList{
					{ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: polKey.Name}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		Eventually(func(g Gomega) {
			cfPol, getErr := api.GetAccessPolicy(ctx, polID)
			g.Expect(getErr).ToNot(HaveOccurred())
			g.Expect(cfPol.AppCount).To(Equal(int64(1)))
		}, time.Second*30, time.Second).Should(Succeed())

		Expect(k8sClient.Delete(ctx, pol)).To(Succeed())
		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, polKey, &v1alpha1.CloudflareAccessReusablePolicy{}))
		}, time.Second*15, time.Second).Should(BeTrue())

		cfPol, err := api.GetAccessPolicy(ctx, polID)
		Expect(err).ToNot(HaveOccurred())
		Expect(cfPol.AppCount).To(Equal(int64(1)))

		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
		Eventually(func() bool {
			return k8serrors.IsNotFound(k8sClient.Get(ctx, appKey, &v1alpha1.CloudflareAccessApplication{}))
		}, time.Second*25, time.Second).Should(BeTrue())
	})

	It("should report InvalidSpec when CloudflareAccessApplication policies are invalid", func() {
		cases := []struct {
			name   string
			policy v1alpha1.CloudflareAccessPolicy
			substr string
		}{
			{
				name: "invalid-both-" + uniqueRunSuffix,
				policy: v1alpha1.CloudflareAccessPolicy{
					Value:     "some-id",
					ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "some-pol"},
				},
				substr: "mutually exclusive",
			},
			{
				name: "invalid-mixed-" + uniqueRunSuffix,
				policy: v1alpha1.CloudflareAccessPolicy{
					Name:      "inline-name",
					Decision:  "allow",
					ValueFrom: &v1alpha1.AccessReusablePolicyReference{Name: "some-pol"},
				},
				substr: "cannot be set when value or valueFrom is specified",
			},
			{
				name:   "invalid-empty-" + uniqueRunSuffix,
				policy: v1alpha1.CloudflareAccessPolicy{},
				substr: "either value/valueFrom or both name and decision",
			},
		}

		for _, tc := range cases {
			key := types.NamespacedName{Name: tc.name, Namespace: testNS}
			createdAppKeys = append(createdAppKeys, key)
			Expect(k8sClient.Create(ctx, &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:     tc.name,
					Domain:   tc.name + ".cf-operator-tests.uk",
					Policies: v1alpha1.CloudflareAccessPolicyList{tc.policy},
				},
			})).To(Succeed())

			Eventually(func(g Gomega) {
				found := &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, key, found)).To(Succeed())
				cond := meta.FindStatusCondition(found.Status.Conditions, statusAvailable)
				g.Expect(cond).ToNot(BeNil())
				g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
				g.Expect(cond.Reason).To(Equal("InvalidSpec"))
				g.Expect(cond.Message).To(ContainSubstring(tc.substr))
			}, time.Second*15, time.Second).Should(Succeed())
		}
	})
})
