//go:build integration

package controller

import (
	"context"
	"time"

	v1alpha1 "github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

var _ = Describe("CloudflareAccessApplication controller", Ordered, func() {
	BeforeAll(func() {
		ctx := context.Background()

		By("Removing all existing access apps")
		apps, err := api.AccessApplications(ctx)
		Expect(err).To(Not(HaveOccurred()))
		for _, app := range apps {
			err = api.DeleteAccessApplication(ctx, app.ID)
			Expect(err).To(Not(HaveOccurred()))
		}
	})

	AfterAll(func() {
		ctx := context.Background()

		By("Removing all existing access apps")
		apps, err := api.AccessApplications(ctx)
		Expect(err).To(Not(HaveOccurred()))
		for _, app := range apps {
			err = api.DeleteAccessApplication(ctx, app.ID)
			Expect(err).To(Not(HaveOccurred()))
		}
	})

	Context("CloudflareAccessApplication controller test", func() {

		const (
			cloudflareName = "cloudflare-app"
			updatedAppName = "updated name"
		)

		ctx := context.Background()

		namespace := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name:      cloudflareName,
				Namespace: cloudflareName,
			},
		}

		BeforeEach(func() {
			logOutput.Clear()

			By("Creating the Namespace to perform the tests")
			_ = k8sClient.Create(ctx, namespace)
		})

		AfterEach(func() {
			By("expect no reconcile errors occurred")
			Expect(logOutput.GetErrorCount()).To(Equal(0), logOutput.GetOutput())
		})

		It("should successfully reconcile CloudflareAccessApplication policies as reusable policies", func() {
			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-two", Namespace: cloudflareName}
			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "integration policies test",
					Domain: "integration-policies.cf-operator-tests.uk",
					Policies: v1alpha1.CloudflareAccessPolicyList{
						{
							Name:     "integration_test",
							Decision: "allow",
							Include: []v1alpha1.CloudFlareAccessGroupRule{
								{
									Emails: []string{"testemail@cf-operator-tests.uk", "testemail2@cf-operator-tests.uk"},
								},
								{
									EmailDomains: []string{"cf-operator-tests.uk"},
								},
							},
						},
					},
				},
			}
			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking the latest Status should have the ID of the resource")
			Eventually(func() string {
				found = &v1alpha1.CloudflareAccessApplication{}
				_ = k8sClient.Get(ctx, typeNamespaceName, found)
				return found.Status.AccessApplicationID
			}, time.Second*10, time.Second).Should(Not(BeEmpty()))

			var cfResource cfcollections.AccessPolicyCollection
			By("Cloudflare resource should equal the spec and use reusable policies")
			Eventually(func(g Gomega) {
				cfResource, err = api.AccessPolicies(ctx, found.Status.AccessApplicationID)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(cfResource).ToNot(BeEmpty())
				g.Expect(found.Spec.Policies).ToNot(BeEmpty())
				g.Expect(cfResource[0].Reusable).To(BeTrue())
				g.Expect(cfResource[0].Name).To(Equal(found.Spec.Policies[0].Name))
				g.Expect(cfResource[0].Include[0].(map[string]interface{})["email"].(map[string]interface{})["email"]).To(Equal(found.Spec.Policies[0].Include[0].Emails[0]))
				g.Expect(cfResource[0].Include[1].(map[string]interface{})["email"].(map[string]interface{})["email"]).To(Equal(found.Spec.Policies[0].Include[0].Emails[1]))
				g.Expect(cfResource[0].Include[2].(map[string]interface{})["email_domain"].(map[string]interface{})["domain"]).To(Equal(found.Spec.Policies[0].Include[1].EmailDomains[0]))
			}, time.Second*25, time.Second).Should(Succeed())

			By("changing a policy")
			Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Succeed())
			found.Spec.Policies[0].Name = "updated_policy"
			found.Spec.Policies[0].Include[0].Emails[0] = "testemail3@cf-operator-tests.uk"
			err = k8sClient.Update(ctx, found)
			Expect(err).To(Not(HaveOccurred()))

			By("Cloudflare resource should equal the updated spec")
			Eventually(func(g Gomega) {
				cfResource, err = api.AccessPolicies(ctx, found.Status.AccessApplicationID)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(cfResource).ToNot(BeEmpty())
				g.Expect(cfResource[0].Reusable).To(BeTrue())
				g.Expect(cfResource[0].Name).To(Equal(found.Spec.Policies[0].Name))
				g.Expect(cfResource[0].Include[0].(map[string]interface{})["email"].(map[string]interface{})["email"]).To(Equal(found.Spec.Policies[0].Include[0].Emails[0]))
				g.Expect(cfResource[0].Include[1].(map[string]interface{})["email"].(map[string]interface{})["email"]).To(Equal(found.Spec.Policies[0].Include[0].Emails[1]))
				g.Expect(cfResource[0].Include[2].(map[string]interface{})["email_domain"].(map[string]interface{})["domain"]).To(Equal(found.Spec.Policies[0].Include[1].EmailDomains[0]))
			}, time.Second*25, time.Second).Should(Succeed())
		})

		It("should migrate pre-existing legacy application policies to reusable policies", func() {
			By("Pre-creating an AccessApplication with a legacy inline policy in Cloudflare")
			domain := "legacy-policy-migration.cf-operator-tests.uk"
			tTrue := true
			tFalse := false
			preApp, err := api.CreateAccessApplication(ctx, cftypes.AccessApplication{
				Name:                    "legacy policy app",
				Domain:                  domain,
				Type:                    cftypes.AccessApplicationTypeSelfHosted,
				AppLauncherVisible:      &tTrue,
				AutoRedirectToIdentity:  &tFalse,
				EnableBindingCookie:     &tFalse,
				HttpOnlyCookieAttribute: &tTrue,
				SessionDuration:         "24h",
			})
			Expect(err).ToNot(HaveOccurred())

			legacyPolicyID, err := api.CreateLegacyApplicationPolicy(ctx, preApp.ID, cftypes.AccessPolicy{
				Name:       "legacy_inline_policy",
				Decision:   "allow",
				Precedence: 1,
				Include: []interface{}{
					cfapi.NewAccessGroupEmail("legacy@cf-operator-tests.uk"),
				},
			})
			Expect(err).ToNot(HaveOccurred())
			Expect(legacyPolicyID).ToNot(BeEmpty())

			initialPolicies, err := api.AccessPolicies(ctx, preApp.ID)
			Expect(err).ToNot(HaveOccurred())
			Expect(initialPolicies).To(HaveLen(1))
			Expect(initialPolicies[0].Reusable).To(BeFalse())

			By("Creating the CloudflareAccessApplication CR matching the existing domain")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-legacy-migrate", Namespace: cloudflareName}
			cr := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "legacy policy app",
					Domain: domain,
					Policies: v1alpha1.CloudflareAccessPolicyList{
						{
							Name:     "legacy_inline_policy",
							Decision: "allow",
							Include: []v1alpha1.CloudFlareAccessGroupRule{
								{
									Emails: []string{"legacy@cf-operator-tests.uk"},
								},
							},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, cr)).To(Succeed())

			By("Verifying the legacy policy is migrated to a reusable policy")
			Eventually(func(g Gomega) {
				found := &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Succeed())
				g.Expect(found.Status.AccessApplicationID).To(Equal(preApp.ID))

				migratedPolicies, pErr := api.AccessPolicies(ctx, preApp.ID)
				g.Expect(pErr).ToNot(HaveOccurred())
				g.Expect(migratedPolicies).To(HaveLen(1))
				g.Expect(migratedPolicies[0].Reusable).To(BeTrue())
				g.Expect(migratedPolicies[0].Name).To(Equal("legacy_inline_policy"))
			}, time.Second*25, time.Second).Should(Succeed())
		})

		It("should fail to reconcile CloudflareAccessApplication policies with bad references", func() {
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-four", Namespace: cloudflareName}

			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "bad-reference policies",
					Domain: "bad-reference-policies.cf-operator-tests.uk",
					Policies: v1alpha1.CloudflareAccessPolicyList{
						{
							Name:     "reference_test",
							Decision: "allow",
							Include: []v1alpha1.CloudFlareAccessGroupRule{{
								AccessGroups: []v1alpha1.AccessGroup{
									{
										ValueFrom: &v1alpha1.AccessGroupReference{
											Name:      "idontexist",
											Namespace: "inanynamespace",
										},
									},
								},
							}},
						},
					},
				},
			}
			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking the Status")
			Eventually(func(g Gomega) {
				err = k8sClient.Get(ctx, typeNamespaceName, apps)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(apps.Status.Conditions).ToNot(BeEmpty())
				g.Expect(apps.Status.Conditions[len(apps.Status.Conditions)-1].Status).To(Equal(metav1.ConditionFalse))
			}, time.Second*10, time.Second).Should(Succeed())
		})

		It("should successfully reconcile CloudflareAccessApplication policies with references", func() {

			By("pre-create an access group")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-three", Namespace: cloudflareName}

			group := &v1alpha1.CloudflareAccessGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: typeNamespaceName.Namespace,
				},
				Spec: v1alpha1.CloudflareAccessGroupSpec{
					Name: "reference test",
					Include: []v1alpha1.CloudFlareAccessGroupRule{
						{
							Emails: []string{"test2@cf-operator-tests.uk"},
						},
					},
				},
			}

			err := k8sClient.Create(ctx, group)
			Expect(err).To(Not(HaveOccurred()))

			By("Wait for the access group ID to be populated")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, group)).To(Succeed())
				g.Expect(group.Status.AccessGroupID).ToNot(BeEmpty())
			}, time.Second*15, time.Second).Should(Succeed())

			By("pre-create a service token")
			token := &v1alpha1.CloudflareServiceToken{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: typeNamespaceName.Namespace,
				},
				Spec: v1alpha1.CloudflareServiceTokenSpec{
					Name: "reference test",
				},
			}

			err = k8sClient.Create(ctx, token)
			Expect(err).To(Not(HaveOccurred()))

			By("Wait for the service token ID to be populated")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, token)).To(Succeed())
				g.Expect(token.Status.ServiceTokenID).ToNot(BeEmpty())
			}, time.Second*15, time.Second).Should(Succeed())

			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "reference policies ",
					Domain: "reference-policies.cf-operator-tests.uk",
					Policies: v1alpha1.CloudflareAccessPolicyList{
						{
							Name:     "reference_test",
							Decision: "allow",
							Include: []v1alpha1.CloudFlareAccessGroupRule{{
								AccessGroups: []v1alpha1.AccessGroup{
									{
										ValueFrom: &v1alpha1.AccessGroupReference{
											Name:      group.Name,
											Namespace: group.Namespace,
										},
									},
								},
								ServiceToken: []v1alpha1.ServiceToken{
									{
										ValueFrom: &v1alpha1.ServiceTokenReference{
											Name:      token.Name,
											Namespace: token.Namespace,
										},
									},
								},
							}},
						},
					},
				},
			}
			err = k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking the Status")
			Eventually(func(g Gomega) {
				err = k8sClient.Get(ctx, typeNamespaceName, apps)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(apps.Status.Conditions).ToNot(BeEmpty())
				g.Expect(apps.Status.Conditions[0].Status).To(Equal(metav1.ConditionTrue))
			}, time.Second*15, time.Second).Should(Succeed())
		})

		It("should successfully reconcile a custom resource for CloudflareAccessApplication", func() {
			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-five", Namespace: cloudflareName}

			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: typeNamespaceName.Namespace,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "integration test",
					Domain: "integration.cf-operator-tests.uk",
				},
			}
			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking if the custom resource was successfully created")
			Eventually(func() error {
				found := &v1alpha1.CloudflareAccessApplication{}
				return k8sClient.Get(ctx, typeNamespaceName, found)
			}, time.Second*10, time.Second).Should(Succeed())

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking the latest Status should have the ID of the resource")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
				g.Expect(found.Status.CreatedAt.Time).To(Equal(found.Status.UpdatedAt.Time))
			}, time.Second*10, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the spec")
			cfResource, err := api.AccessApplication(ctx, found.Status.AccessApplicationID)
			Expect(err).To(Not(HaveOccurred()))
			Expect(cfResource.Name).To(Equal(found.Spec.Name))

			By("Get the latest version of the resource")
			Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
			By("Updating the name of the resource")
			found.Spec.Name = updatedAppName
			Expect(k8sClient.Update(ctx, found)).To(Not(HaveOccurred()))

			By("Checking the latest Status should have the update")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Spec.Name).To(Equal(updatedAppName))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
			}, time.Second*25, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the updated spec")
			Eventually(func(g Gomega) {
				cfResource, err = api.AccessApplication(ctx, found.Status.AccessApplicationID)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(cfResource.Name).To(Equal(found.Spec.Name))
			}, time.Second*45, time.Second).Should(Succeed(), logOutput.GetOutput())

			By("Cloudflare resource should be deleted")
			Expect(k8sClient.Delete(ctx, apps)).To(Not(HaveOccurred()))

			By("Checking if the custom resource was successfully deleted")
			Eventually(func() error {
				return k8sClient.Get(ctx, typeNamespaceName, apps)
			}, time.Second*10, time.Second).Should(Not(Succeed()))
		})

		It("should successfully reconcile a custom resource for CloudflareAccessApplication", func() {
			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			typeNamespaceName := types.NamespacedName{Name: cloudflareName, Namespace: cloudflareName}

			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      cloudflareName,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "integration test",
					Domain: "integration.cf-operator-tests.uk",
				},
			}
			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking if the custom resource was successfully created")
			Eventually(func() error {
				found := &v1alpha1.CloudflareAccessApplication{}
				return k8sClient.Get(ctx, typeNamespaceName, found)
			}, time.Minute, time.Second).Should(Succeed())

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking the latest Status should have the ID of the resource")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
				g.Expect(found.Status.CreatedAt.Time).To(Equal(found.Status.UpdatedAt.Time))
			}, time.Second*10, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the spec")
			cfResource, err := api.AccessApplication(ctx, found.Status.AccessApplicationID)
			Expect(err).To(Not(HaveOccurred()))
			Expect(cfResource.Name).To(Equal(found.Spec.Name))

			By("Get the latest version of the resource")
			Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
			By("Updating the name of the resource")
			found.Spec.Name = updatedAppName
			Expect(k8sClient.Update(ctx, found)).To(Not(HaveOccurred()))

			By("Checking the latest Status should have the update")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Spec.Name).To(Equal(updatedAppName))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
			}, time.Second*25, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the updated spec")
			Eventually(func(g Gomega) {
				cfResource, err = api.AccessApplication(ctx, found.Status.AccessApplicationID)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(cfResource.Name).To(Equal(found.Spec.Name))
			}, time.Second*45, time.Second).Should(Succeed(), logOutput.GetOutput())
		})

		It("should be able to set a LogoURL for CloudflareAccessApplication", func() {
			By("Creating the custom resource for the Kind CloudflareAccessApplication")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-six", Namespace: cloudflareName}

			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: typeNamespaceName.Namespace,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:    "integration test logo",
					Domain:  "integration-logo-test.cf-operator-tests.uk",
					LogoURL: "https://www.cloudflare.com/img/logo-web-badges/cf-logo-on-white-bg.svg",
				},
			}
			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking if the custom resource was successfully created")
			Eventually(func() error {
				found := &v1alpha1.CloudflareAccessApplication{}
				return k8sClient.Get(ctx, typeNamespaceName, found)
			}, time.Minute, time.Second).Should(Succeed())

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking the latest Status should have the ID of the resource")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
				g.Expect(found.Status.CreatedAt.Time).To(Equal(found.Status.UpdatedAt.Time))
			}, time.Second*10, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the spec")
			cfResource, err := api.AccessApplication(ctx, found.Status.AccessApplicationID)
			Expect(err).To(Not(HaveOccurred()))
			Expect(cfResource.Name).To(Equal(found.Spec.Name))
		})

		It("should successfully reconcile CloudflareAccessApplication whose AccessApplicationID references a missing Application", func() {
			By("Recreating the custom resource for the Kind CloudflareAccessApplication")
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-seven", Namespace: cloudflareName}

			previousCreatedAndUpdatedDate := metav1.NewTime(time.Now().Add(-time.Hour * 24))
			apps := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:   "missing application",
					Domain: "recreate-application.cf-operator-tests.uk",
				},
			}

			err := k8sClient.Create(ctx, apps)
			Expect(err).To(Not(HaveOccurred()))

			By("Checking if the custom resource was successfully created")
			Eventually(func() error {
				found := &v1alpha1.CloudflareAccessApplication{}
				return k8sClient.Get(ctx, typeNamespaceName, found)
			}, time.Minute, time.Second).Should(Succeed())

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking the latest Status should have the ID of the resource")

			oldAccessApplicationID := ""

			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
				oldAccessApplicationID = found.Status.AccessApplicationID
				g.Expect(found.Status.CreatedAt.Time).To(Equal(found.Status.UpdatedAt.Time))
				g.Expect(found.Status.CreatedAt.Time.After(previousCreatedAndUpdatedDate.Time)).To(BeTrue())
				g.Expect(found.Status.UpdatedAt.Time.After(previousCreatedAndUpdatedDate.Time)).To(BeTrue())
			}, time.Second*10, time.Second).Should(Succeed())

			Expect(api.DeleteAccessApplication(ctx, found.Status.AccessApplicationID)).To(Not(HaveOccurred()))

			By("re-trigger reconcile by updating access application")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				found.Spec.Name = updatedAppName
				g.Expect(k8sClient.Update(ctx, found)).To(Not(HaveOccurred()))
			}, time.Second*10, time.Second).Should(Succeed())

			By("Checking the latest Status should have the ID of the resource")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Not(HaveOccurred()))
				g.Expect(found.Status.AccessApplicationID).ToNot(Equal(oldAccessApplicationID))
			}, time.Second*10, time.Second).Should(Succeed())

			By("Cloudflare resource should equal the updated spec")
			Eventually(func(g Gomega) {
				cfResource, err := api.AccessApplication(ctx, found.Status.AccessApplicationID)
				g.Expect(err).To(Not(HaveOccurred()))
				g.Expect(cfResource.Name).To(Equal(found.Spec.Name))
			}, time.Second*45, time.Second).Should(Succeed(), logOutput.GetOutput())
		})

		It("should successfully reconcile a SaaS OIDC CloudflareAccessApplication and manage its Secret", func() {
			typeNamespaceName := types.NamespacedName{Name: "cloudflare-app-saas-oidc", Namespace: cloudflareName}
			tTrue := true
			tFalse := false

			app := &v1alpha1.CloudflareAccessApplication{
				ObjectMeta: metav1.ObjectMeta{
					Name:      typeNamespaceName.Name,
					Namespace: namespace.Name,
				},
				Spec: v1alpha1.CloudflareAccessApplicationSpec{
					Name:                   "integration saas oidc test",
					Type:                   v1alpha1.AccessApplicationType(cftypes.AccessApplicationTypeSaaS),
					AppLauncherVisible:     &tTrue,
					AutoRedirectToIdentity: &tFalse,
					SaaSApp: &v1alpha1.CloudflareAccessSaaSAppSpec{
						AuthType: "oidc",
						RedirectURIs: []string{
							"https://oidc-test.cf-operator-tests.uk/auth/oidc/callback",
						},
						GrantTypes: []string{
							"authorization_code",
							"authorization_code_with_pkce",
						},
						Scopes: []string{
							"openid",
							"email",
							"profile",
						},
						AppLauncherURL: "https://oidc-test.cf-operator-tests.uk",
					},
					Policies: v1alpha1.CloudflareAccessPolicyList{
						{
							Name:     "saas_oidc_allow",
							Decision: "allow",
							Include: []v1alpha1.CloudFlareAccessGroupRule{
								{
									EmailDomains: []string{"cf-operator-tests.uk"},
								},
							},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())

			found := &v1alpha1.CloudflareAccessApplication{}
			By("Checking status fields are populated")
			Eventually(func(g Gomega) {
				found = &v1alpha1.CloudflareAccessApplication{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Succeed())
				g.Expect(found.Status.AccessApplicationID).ToNot(BeEmpty())
				g.Expect(found.Status.ClientID).ToNot(BeEmpty())
				g.Expect(found.Status.Issuer).ToNot(BeEmpty())
				g.Expect(found.Status.DiscoveryURL).ToNot(BeEmpty())
				g.Expect(found.Status.SecretRef).ToNot(BeNil())
				g.Expect(found.Status.SecretRef.Name).To(Equal(typeNamespaceName.Name))
			}, time.Second*25, time.Second).Should(Succeed(), logOutput.GetOutput())

			secret := &corev1.Secret{}
			By("Checking owned Secret contains expected OIDC keys and owner reference")
			Eventually(func(g Gomega) {
				secret = &corev1.Secret{}
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, secret)).To(Succeed())
				g.Expect(string(secret.Data["clientId"])).To(Equal(found.Status.ClientID))
				g.Expect(string(secret.Data["clientSecret"])).ToNot(BeEmpty())
				g.Expect(string(secret.Data["issuer"])).To(Equal(found.Status.Issuer))
				g.Expect(string(secret.Data["discoveryUrl"])).To(Equal(found.Status.DiscoveryURL))
				g.Expect(string(secret.Data["authorizationEndpoint"])).ToNot(BeEmpty())
				g.Expect(string(secret.Data["tokenEndpoint"])).ToNot(BeEmpty())
				g.Expect(string(secret.Data["jwksEndpoint"])).ToNot(BeEmpty())
				g.Expect(string(secret.Data["userinfoEndpoint"])).ToNot(BeEmpty())
				g.Expect(string(secret.Data["applicationId"])).To(Equal(found.Status.AccessApplicationID))
				g.Expect(secret.OwnerReferences).ToNot(BeEmpty())
				g.Expect(secret.OwnerReferences[0].Name).To(Equal(found.Name))
			}, time.Second*15, time.Second).Should(Succeed())

			initialClientID := string(secret.Data["clientId"])
			initialClientSecret := string(secret.Data["clientSecret"])

			By("Checking reusable policy is attached in Cloudflare")
			Eventually(func(g Gomega) {
				pols, pErr := api.AccessPolicies(ctx, found.Status.AccessApplicationID)
				g.Expect(pErr).ToNot(HaveOccurred())
				g.Expect(pols).To(HaveLen(1))
				g.Expect(pols[0].Reusable).To(BeTrue())
				g.Expect(pols[0].Name).To(Equal("saas_oidc_allow"))
			}, time.Second*25, time.Second).Should(Succeed())

			By("Updating name, redirectUris, and policy name")
			updatedName := "integration saas oidc updated"
			updatedRedirect := "https://oidc-test-updated.cf-operator-tests.uk/auth/oidc/callback"
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, typeNamespaceName, found)).To(Succeed())
				found.Spec.Name = updatedName
				found.Spec.SaaSApp.RedirectURIs = append(found.Spec.SaaSApp.RedirectURIs, updatedRedirect)
				found.Spec.Policies[0].Name = "saas_oidc_allow_updated"
				g.Expect(k8sClient.Update(ctx, found)).To(Succeed())
			}, time.Second*10, time.Second).Should(Succeed())

			By("Verifying Cloudflare reflects updates and Secret credentials are preserved")
			Eventually(func(g Gomega) {
				cfResource, err := api.AccessApplication(ctx, found.Status.AccessApplicationID)
				g.Expect(err).ToNot(HaveOccurred())
				g.Expect(cfResource.Name).To(Equal(updatedName))
				g.Expect(cfResource.SaaSApp).ToNot(BeNil())
				g.Expect(cfResource.SaaSApp.RedirectURIs).To(ContainElements(
					"https://oidc-test.cf-operator-tests.uk/auth/oidc/callback",
					updatedRedirect,
				))

				pols, pErr := api.AccessPolicies(ctx, found.Status.AccessApplicationID)
				g.Expect(pErr).ToNot(HaveOccurred())
				g.Expect(pols).To(HaveLen(1))
				g.Expect(pols[0].Name).To(Equal("saas_oidc_allow_updated"))

				g.Expect(k8sClient.Get(ctx, typeNamespaceName, secret)).To(Succeed())
				g.Expect(string(secret.Data["clientId"])).To(Equal(initialClientID))
				g.Expect(string(secret.Data["clientSecret"])).To(Equal(initialClientSecret))
			}, time.Second*35, time.Second).Should(Succeed(), logOutput.GetOutput())

			By("Deleting the SaaS OIDC CR and verifying Cloudflare cleanup")
			appID := found.Status.AccessApplicationID
			Expect(k8sClient.Delete(ctx, found)).To(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, typeNamespaceName, found)
			}, time.Second*15, time.Second).Should(Not(Succeed()))
			Eventually(func() bool {
				_, err := api.AccessApplication(ctx, appID)
				return cfapi.IsNotFoundError(err)
			}, time.Second*15, time.Second).Should(BeTrue())
		})
	})
})
