package cfcollections_test

import (
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("AccessApp", Label("AccessApp"), func() {
	Context("AccessApp test", func() {
		It("Empty Apps should be equal", func() {
			first := cftypes.AccessApplication{}
			second := cftypes.AccessApplication{}

			Expect(cfcollections.AccessAppEqual(first, second)).To(BeTrue())
		})

		It("Differences should no be equal", func() {
			first := cftypes.AccessApplication{
				Name: "first",
			}
			second := cftypes.AccessApplication{
				Name: "second",
			}

			Expect(cfcollections.AccessAppEqual(first, second)).To(BeFalse())
		})

		It("Self-hosted apps should compare domain and session fields", func() {
			tTrue := true
			tFalse := false
			first := cftypes.AccessApplication{
				Name:                    "app",
				Domain:                  "a.example.com",
				Type:                    cftypes.AccessApplicationTypeSelfHosted,
				AppLauncherVisible:      &tTrue,
				AutoRedirectToIdentity:  &tFalse,
				EnableBindingCookie:     &tFalse,
				HttpOnlyCookieAttribute: &tTrue,
				SessionDuration:         "24h",
			}
			second := first
			second.Domain = "b.example.com"

			Expect(cfcollections.AccessAppEqual(first, second)).To(BeFalse())
		})

		It("SaaS apps should ignore domain, session, client credentials, and slice ordering", func() {
			tTrue := true
			tFalse := false
			first := cftypes.AccessApplication{
				Name:                    "ha-oidc",
				Domain:                  "",
				Type:                    cftypes.AccessApplicationTypeSaaS,
				AppLauncherVisible:      &tTrue,
				AutoRedirectToIdentity:  &tTrue,
				EnableBindingCookie:     nil,
				HttpOnlyCookieAttribute: nil,
				SessionDuration:         "",
				SaaSApp: &cftypes.SaaSApp{
					AuthType:            "oidc",
					ClientID:            "cf-generated-id",
					ClientSecret:        "cf-generated-secret",
					PublicKey:           "cf-public-key",
					RedirectURIs:        []string{"https://b.example.com/cb", "https://a.example.com/cb"},
					GrantTypes:          []string{"authorization_code_with_pkce", "authorization_code"},
					Scopes:              []string{"profile", "email", "openid"},
					AppLauncherURL:      "https://a.example.com",
					AccessTokenLifetime: "1h",
				},
			}
			second := cftypes.AccessApplication{
				Name:                    "ha-oidc",
				Domain:                  "ignored.example.com",
				Type:                    cftypes.AccessApplicationTypeSaaS,
				AppLauncherVisible:      &tTrue,
				AutoRedirectToIdentity:  &tTrue,
				EnableBindingCookie:     &tFalse,
				HttpOnlyCookieAttribute: &tTrue,
				SessionDuration:         "24h",
				SaaSApp: &cftypes.SaaSApp{
					AuthType:                     "oidc",
					RedirectURIs:                 []string{"https://a.example.com/cb", "https://b.example.com/cb"},
					GrantTypes:                   []string{"authorization_code", "authorization_code_with_pkce"},
					Scopes:                       []string{"openid", "email", "profile"},
					AppLauncherURL:               "https://a.example.com",
					AllowPKCEWithoutClientSecret: &tFalse,
					RefreshTokenOptions:          &cftypes.OIDCRefreshTokenOptions{},
					HybridAndImplicitOptions:     &cftypes.OIDCHybridAndImplicitOptions{},
				},
			}

			Expect(cfcollections.AccessAppEqual(first, second)).To(BeTrue())
		})

		It("SaaS apps should detect differences in OIDC configuration", func() {
			tTrue := true
			tFalse := false
			base := cftypes.AccessApplication{
				Name:                   "ha-oidc",
				Type:                   cftypes.AccessApplicationTypeSaaS,
				AppLauncherVisible:     &tTrue,
				AutoRedirectToIdentity: &tFalse,
				SaaSApp: &cftypes.SaaSApp{
					AuthType:       "oidc",
					RedirectURIs:   []string{"https://a.example.com/cb"},
					GrantTypes:     []string{"authorization_code"},
					Scopes:         []string{"openid", "email", "profile"},
					AppLauncherURL: "https://a.example.com",
				},
			}

			diffRedirect := base
			diffRedirect.SaaSApp = &cftypes.SaaSApp{
				AuthType:       "oidc",
				RedirectURIs:   []string{"https://b.example.com/cb"},
				GrantTypes:     []string{"authorization_code"},
				Scopes:         []string{"openid", "email", "profile"},
				AppLauncherURL: "https://a.example.com",
			}
			Expect(cfcollections.AccessAppEqual(base, diffRedirect)).To(BeFalse())

			diffScopes := base
			diffScopes.SaaSApp = &cftypes.SaaSApp{
				AuthType:       "oidc",
				RedirectURIs:   []string{"https://a.example.com/cb"},
				GrantTypes:     []string{"authorization_code"},
				Scopes:         []string{"openid", "email"},
				AppLauncherURL: "https://a.example.com",
			}
			Expect(cfcollections.AccessAppEqual(base, diffScopes)).To(BeFalse())

			diffGrant := base
			diffGrant.SaaSApp = &cftypes.SaaSApp{
				AuthType:       "oidc",
				RedirectURIs:   []string{"https://a.example.com/cb"},
				GrantTypes:     []string{"authorization_code_with_pkce"},
				Scopes:         []string{"openid", "email", "profile"},
				AppLauncherURL: "https://a.example.com",
			}
			Expect(cfcollections.AccessAppEqual(base, diffGrant)).To(BeFalse())

			diffLauncher := base
			diffLauncher.SaaSApp = &cftypes.SaaSApp{
				AuthType:       "oidc",
				RedirectURIs:   []string{"https://a.example.com/cb"},
				GrantTypes:     []string{"authorization_code"},
				Scopes:         []string{"openid", "email", "profile"},
				AppLauncherURL: "https://other.example.com",
			}
			Expect(cfcollections.AccessAppEqual(base, diffLauncher)).To(BeFalse())

			diffPKCE := base
			diffPKCE.SaaSApp = &cftypes.SaaSApp{
				AuthType:                     "oidc",
				RedirectURIs:                 []string{"https://a.example.com/cb"},
				GrantTypes:                   []string{"authorization_code"},
				Scopes:                       []string{"openid", "email", "profile"},
				AppLauncherURL:               "https://a.example.com",
				AllowPKCEWithoutClientSecret: &tTrue,
			}
			Expect(cfcollections.AccessAppEqual(base, diffPKCE)).To(BeFalse())

			diffClaim := base
			diffClaim.SaaSApp = &cftypes.SaaSApp{
				AuthType:       "oidc",
				RedirectURIs:   []string{"https://a.example.com/cb"},
				GrantTypes:     []string{"authorization_code"},
				Scopes:         []string{"openid", "email", "profile"},
				AppLauncherURL: "https://a.example.com",
				CustomClaims: []cftypes.OIDCCustomClaim{
					{Name: "role", Scope: "profile"},
				},
			}
			Expect(cfcollections.AccessAppEqual(base, diffClaim)).To(BeFalse())
		})
	})
})
