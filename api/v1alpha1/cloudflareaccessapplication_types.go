/*
Copyright 2022.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	"fmt"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// AccessApplicationType represents the Cloudflare Access application type.
type AccessApplicationType string

// CloudflareAccessApplicationSpec defines the desired state of CloudflareAccessApplication.
type CloudflareAccessApplicationSpec struct {
	// Name of the Cloudflare Access Application
	Name string `json:"name"`

	// The domain and path that Access will secure.
	// ex: "test.example.com/admin"
	// +optional
	Domain string `json:"domain,omitempty"`

	// The application type. defaults to "self_hosted"
	// +optional
	// +kubebuilder:default=self_hosted
	Type AccessApplicationType `json:"type,omitempty"`

	// SaaSApp configures a Cloudflare Access SaaS application (when type is "saas").
	// +optional
	SaaSApp *CloudflareAccessSaaSAppSpec `json:"saasApp,omitempty"`

	// Displays the application in the App Launcher.
	// +optional
	// +kubebuilder:default=true
	AppLauncherVisible *bool `json:"appLauncherVisible,omitempty"`

	// The identity providers your users can select when connecting to this application. Defaults to all IdPs configured in your account.
	// ex: ["699d98642c564d2e855e9661899b7252"]
	// +optional
	// +kubebuilder:default={}
	AllowedIdps []string `json:"allowedIdps,omitempty"`

	// When set to true, users skip the identity provider selection step during login.
	// You must specify only one identity provider in allowed_idps.
	// +optional
	// +kubebuilder:default=false
	AutoRedirectToIdentity *bool `json:"autoRedirectToIdentity,omitempty"`

	// Policies is the ordered set of policies that should be applied to the application
	// Order determines precidence
	// +optional
	Policies CloudflareAccessPolicyList `json:"policies,omitempty"`

	// SessionDuration is the length of the session duration.
	// +optional
	// +kubebuilder:default="24h"
	SessionDuration string `json:"sessionDuration,omitempty"`

	// Enables the binding cookie, which increases security against compromised authorization tokens and CSRF attacks.
	// +optional
	// +kubebuilder:default=false
	EnableBindingCookie *bool `json:"enableBindingCookie,omitempty"`

	// Enables the HttpOnly cookie attribute, which increases security against XSS attacks.
	// +optional
	// +kubebuilder:default=true
	HTTPOnlyCookieAttribute *bool `json:"httpOnlyCookieAttribute,omitempty"`

	// The image URL for the logo shown in the App Launcher dashboard
	// +optional
	LogoURL string `json:"logoUrl,omitempty"`
}

// CloudflareAccessSaaSAppSpec configures a Cloudflare Access SaaS OIDC application.
type CloudflareAccessSaaSAppSpec struct {
	// Authentication protocol used for the SaaS app. Currently only "oidc" is supported.
	// +optional
	// +kubebuilder:default=oidc
	// +kubebuilder:validation:Enum=oidc
	AuthType string `json:"authType,omitempty"`

	// The permitted URLs for Cloudflare to return authorization codes and tokens.
	// +optional
	RedirectURIs []string `json:"redirectUris,omitempty"`

	// The OIDC flows supported by this application.
	// +optional
	// +kubebuilder:default={"authorization_code"}
	GrantTypes []string `json:"grantTypes,omitempty"`

	// The user information scopes shared with the application.
	// +optional
	// +kubebuilder:default={"openid","email","profile"}
	Scopes []string `json:"scopes,omitempty"`

	// The URL where this application's tile redirects users.
	// +optional
	AppLauncherURL string `json:"appLauncherUrl,omitempty"`

	// The lifetime of the OIDC access token after creation (1m to 24h).
	// +optional
	AccessTokenLifetime string `json:"accessTokenLifetime,omitempty"`

	// If client secret should not be required on the token endpoint when authorization_code_with_pkce grant is used.
	// +optional
	AllowPKCEWithoutClientSecret *bool `json:"allowPkceWithoutClientSecret,omitempty"`

	// A regex to filter Cloudflare groups returned in ID token and userinfo endpoint.
	// +optional
	GroupFilterRegex string `json:"groupFilterRegex,omitempty"`

	// Options for refresh tokens.
	// +optional
	RefreshTokenOptions *OIDCRefreshTokenOptions `json:"refreshTokenOptions,omitempty"`

	// Options for hybrid and implicit OIDC flows.
	// +optional
	HybridAndImplicitOptions *OIDCHybridAndImplicitOptions `json:"hybridAndImplicitOptions,omitempty"`

	// Custom claims to include in OIDC tokens.
	// +optional
	CustomClaims []OIDCCustomClaim `json:"customClaims,omitempty"`

	// Template to apply for the generated Kubernetes Secret containing OIDC credentials.
	// +optional
	// +kubebuilder:default={"metadata": {}}
	SecretTemplate SaaSSecretTemplateSpec `json:"secretTemplate,omitempty"`
}

// OIDCRefreshTokenOptions configures refresh token behavior for an OIDC SaaS app.
type OIDCRefreshTokenOptions struct {
	// How long a refresh token will be valid for after creation (e.g. "1h", "7d"). Must be longer than 1m.
	// +optional
	Lifetime string `json:"lifetime,omitempty"`
}

// OIDCHybridAndImplicitOptions configures hybrid and implicit OIDC flow options.
type OIDCHybridAndImplicitOptions struct {
	// If an ID token should be returned from the OIDC Authorization endpoint.
	// +optional
	ReturnIDTokenFromAuthorizationEndpoint *bool `json:"returnIdTokenFromAuthorizationEndpoint,omitempty"`

	// If an access token should be returned from the OIDC Authorization endpoint.
	// +optional
	ReturnAccessTokenFromAuthorizationEndpoint *bool `json:"returnAccessTokenFromAuthorizationEndpoint,omitempty"`
}

// OIDCCustomClaim configures a custom claim in an OIDC token.
type OIDCCustomClaim struct {
	// The name of the claim.
	Name string `json:"name"`

	// If the claim is required when building an OIDC token.
	// +optional
	Required *bool `json:"required,omitempty"`

	// The scope of the claim.
	// +optional
	// +kubebuilder:validation:Enum=groups;profile;email;openid
	Scope string `json:"scope,omitempty"`

	// The source of the claim value.
	// +optional
	Source *OIDCCustomClaimSource `json:"source,omitempty"`
}

// OIDCCustomClaimSource specifies the source IdP claim for a custom claim.
type OIDCCustomClaimSource struct {
	// The name of the IdP claim.
	// +optional
	Name string `json:"name,omitempty"`

	// A mapping from IdP ID to claim name.
	// +optional
	NameByIdP map[string]string `json:"nameByIdp,omitempty"`
}

// SaaSSecretTemplateSpec configures the generated Kubernetes Secret for a SaaS OIDC application.
type SaaSSecretTemplateSpec struct {
	// Standard object's metadata.
	// More info: https://git.k8s.io/community/contributors/devel/api-conventions.md#metadata
	// +optional
	// +nullable
	// +kubebuilder:validation:XPreserveUnknownFields
	metav1.ObjectMeta `json:"metadata,omitempty" protobuf:"bytes,1,opt,name=metadata"`

	// Key that stores the OIDC client ID. Defaults to "clientId".
	// +optional
	// +kubebuilder:default=clientId
	ClientIDKey string `json:"clientIdKey,omitempty"`

	// Key that stores the OIDC client secret. Defaults to "clientSecret".
	// +optional
	// +kubebuilder:default=clientSecret
	ClientSecretKey string `json:"clientSecretKey,omitempty"`

	// Key that stores the OIDC issuer URL. Defaults to "issuer".
	// +optional
	// +kubebuilder:default=issuer
	IssuerKey string `json:"issuerKey,omitempty"`

	// Key that stores the OIDC discovery URL. Defaults to "discoveryUrl".
	// +optional
	// +kubebuilder:default=discoveryUrl
	DiscoveryURLKey string `json:"discoveryUrlKey,omitempty"`
}

// EffectiveClientIDKey returns the configured client ID secret key or its default.
func (s SaaSSecretTemplateSpec) EffectiveClientIDKey() string {
	if s.ClientIDKey != "" {
		return s.ClientIDKey
	}

	return "clientId"
}

// EffectiveClientSecretKey returns the configured client secret key or its default.
func (s SaaSSecretTemplateSpec) EffectiveClientSecretKey() string {
	if s.ClientSecretKey != "" {
		return s.ClientSecretKey
	}

	return "clientSecret"
}

// EffectiveIssuerKey returns the configured issuer URL secret key or its default.
func (s SaaSSecretTemplateSpec) EffectiveIssuerKey() string {
	if s.IssuerKey != "" {
		return s.IssuerKey
	}

	return "issuer"
}

// EffectiveDiscoveryURLKey returns the configured discovery URL secret key or its default.
func (s SaaSSecretTemplateSpec) EffectiveDiscoveryURLKey() string {
	if s.DiscoveryURLKey != "" {
		return s.DiscoveryURLKey
	}

	return "discoveryUrl"
}

// SaaSSecretRef describes the generated Secret holding SaaS OIDC credentials.
type SaaSSecretRef struct {
	// Reference to the secret.
	corev1.LocalObjectReference `json:"reference,omitempty"`

	// Key that stores the OIDC client ID.
	ClientIDKey string `json:"clientIdKey,omitempty"`

	// Key that stores the OIDC client secret.
	ClientSecretKey string `json:"clientSecretKey,omitempty"`

	// Key that stores the OIDC issuer URL.
	IssuerKey string `json:"issuerKey,omitempty"`

	// Key that stores the OIDC discovery URL.
	DiscoveryURLKey string `json:"discoveryUrlKey,omitempty"`
}

// CloudflareAccessPolicy defines an inline Access policy or a reference to a reusable Access policy.
type CloudflareAccessPolicy struct {
	// ID of an existing Cloudflare Access reusable policy.
	// Cannot be used with valueFrom or inline policy fields.
	// +optional
	// +kubebuilder:validation:MinLength=1
	Value string `json:"value,omitempty"`

	// Reference to a CloudflareAccessReusablePolicy CR.
	// Cannot be used with value or inline policy fields.
	// +optional
	ValueFrom *AccessReusablePolicyReference `json:"valueFrom,omitempty"`

	// Name of the Cloudflare Access Policy
	// +optional
	Name string `json:"name,omitempty"`

	// Decision ex: allow, deny, non_identity, bypass - defaults to allow
	// +optional
	Decision string `json:"decision,omitempty"`

	// Rules evaluated with an OR logical operator. A user needs to meet only one of the Include rules.
	// +optional
	Include []CloudFlareAccessGroupRule `json:"include,omitempty"`

	// Rules evaluated with an AND logical operator. To match the policy, a user must meet all of the Require rules.
	// +optional
	Require []CloudFlareAccessGroupRule `json:"require,omitempty"`

	// Rules evaluated with a NOT logical operator. To match the policy, a user cannot meet any of the Exclude rules.
	// +optional
	Exclude []CloudFlareAccessGroupRule `json:"exclude,omitempty"`
}

// IsReference returns true when this entry references an existing reusable policy instead of defining one inline.
func (c CloudflareAccessPolicy) IsReference() bool {
	return c.Value != "" || c.ValueFrom != nil
}

// Validate checks that a policy entry specifies either a reusable policy reference or an inline policy definition.
func (c CloudflareAccessPolicy) Validate() error {
	if c.Value != "" && c.ValueFrom != nil {
		return fmt.Errorf("value and valueFrom are mutually exclusive")
	}

	hasInline := c.Name != "" || c.Decision != "" || len(c.Include) > 0 || len(c.Require) > 0 || len(c.Exclude) > 0
	if c.IsReference() {
		if hasInline {
			return fmt.Errorf("inline policy fields (name, decision, include, require, exclude) cannot be set when value or valueFrom is specified")
		}
		if c.ValueFrom != nil && c.ValueFrom.Name == "" {
			return fmt.Errorf("valueFrom.name must be specified")
		}

		return nil
	}

	if c.Name == "" || c.Decision == "" {
		return fmt.Errorf("either value/valueFrom or both name and decision must be specified")
	}

	return nil
}

func (c CloudflareAccessPolicy) GetInclude() []CloudFlareAccessGroupRule {
	return c.Include
}

func (c CloudflareAccessPolicy) GetExclude() []CloudFlareAccessGroupRule {
	return c.Exclude
}

func (c CloudflareAccessPolicy) GetRequire() []CloudFlareAccessGroupRule {
	return c.Require
}

type CloudflareAccessPolicyList []CloudflareAccessPolicy

// Validate validates every policy entry in the list.
func (aps CloudflareAccessPolicyList) Validate() error {
	for i, policy := range aps {
		if err := policy.Validate(); err != nil {
			return fmt.Errorf("spec.policies[%d]: %w", i, err)
		}
	}

	return nil
}

// HasReferences returns true if any entry in the policy list references a reusable policy.
func (aps CloudflareAccessPolicyList) HasReferences() bool {
	for _, policy := range aps {
		if policy.IsReference() {
			return true
		}
	}

	return false
}

func (aps CloudflareAccessPolicyList) ToCloudflare() cfcollections.AccessPolicyCollection {
	ret := cfcollections.AccessPolicyCollection{}

	for i, policy := range aps {
		if policy.IsReference() {
			ret = append(ret, cftypes.AccessPolicy{
				ID:         policy.Value,
				Precedence: i + 1,
				Reusable:   true,
				Referenced: true,
			})

			continue
		}

		transformed := cftypes.AccessPolicy{
			Name:       policy.Name,
			Precedence: i + 1,
			Decision:   policy.Decision,
		}

		managedCRFields := CloudFlareAccessGroupRuleGroups{
			policy.Include,
			policy.Exclude,
			policy.Require,
		}

		managedCFFields := []*[]interface{}{
			&transformed.Include,
			&transformed.Exclude,
			&transformed.Require,
		}

		managedCRFields.TransformCloudflareRuleFields(managedCFFields)

		ret = append(ret, transformed)
	}

	return ret
}

// CloudflareAccessApplicationStatus defines the observed state of CloudflareAccessApplication.
type CloudflareAccessApplicationStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	AccessApplicationID string      `json:"accessApplicationId,omitempty"`
	CreatedAt           metav1.Time `json:"createdAt,omitempty"`
	UpdatedAt           metav1.Time `json:"updatedAt,omitempty"`

	// ClientID is the OIDC client ID for SaaS applications.
	// +optional
	ClientID string `json:"clientId,omitempty"`

	// Issuer is the OIDC issuer URL for SaaS applications.
	// +optional
	Issuer string `json:"issuer,omitempty"`

	// DiscoveryURL is the OIDC well-known discovery URL for SaaS applications.
	// +optional
	DiscoveryURL string `json:"discoveryUrl,omitempty"`

	// SecretRef is the reference to the generated Secret for SaaS OIDC applications.
	// +optional
	// +nullable
	SecretRef *SaaSSecretRef `json:"secretRef,omitempty"`

	// ManagedPolicyIDs tracks reusable policy IDs created and owned inline by this application.
	// +optional
	ManagedPolicyIDs []string `json:"managedPolicyIds,omitempty"`

	// ReferencedPolicyIDs tracks reusable policy IDs referenced via value or valueFrom.
	// +optional
	ReferencedPolicyIDs []string `json:"referencedPolicyIds,omitempty"`

	// Conditions store the status conditions of the CloudflareAccessApplication
	// +operator-sdk:csv:customresourcedefinitions:type=status
	Conditions []metav1.Condition `json:"conditions,omitempty" patchMergeKey:"type" patchStrategy:"merge" protobuf:"bytes,1,rep,name=conditions"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// CloudflareAccessApplication is the Schema for the cloudflareaccessapplications API.
type CloudflareAccessApplication struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CloudflareAccessApplicationSpec   `json:"spec,omitempty"`
	Status CloudflareAccessApplicationStatus `json:"status,omitempty"`
}

func (c *CloudflareAccessApplication) GetType() string {
	return "CloudflareAccessApplication"
}

func (c *CloudflareAccessApplication) GetID() string {
	return c.Status.AccessApplicationID
}

func (c *CloudflareAccessApplication) UnderDeletion() bool {
	return !c.ObjectMeta.DeletionTimestamp.IsZero()
}

// IsSaaS returns true when this application is configured as a Cloudflare Access SaaS app.
func (c *CloudflareAccessApplication) IsSaaS() bool {
	return cftypes.AccessApplicationType(c.Spec.Type) == cftypes.AccessApplicationTypeSaaS
}

func (c *CloudflareAccessApplication) ToCloudflare() cftypes.AccessApplication {
	allowedIdps := []string{}
	if c.Spec.AllowedIdps != nil {
		allowedIdps = c.Spec.AllowedIdps
	}

	appType := cftypes.AccessApplicationType(c.Spec.Type)
	if appType == "" {
		appType = cftypes.AccessApplicationTypeSelfHosted
	}

	app := cftypes.AccessApplication{
		Name:                    c.Spec.Name,
		ID:                      c.Status.AccessApplicationID,
		CreatedAt:               &c.Status.CreatedAt.Time,
		UpdatedAt:               &c.Status.UpdatedAt.Time,
		Domain:                  c.Spec.Domain,
		Type:                    appType,
		AppLauncherVisible:      c.Spec.AppLauncherVisible,
		AllowedIdps:             allowedIdps,
		AutoRedirectToIdentity:  c.Spec.AutoRedirectToIdentity,
		SessionDuration:         c.Spec.SessionDuration,
		EnableBindingCookie:     c.Spec.EnableBindingCookie,
		HttpOnlyCookieAttribute: c.Spec.HTTPOnlyCookieAttribute,
		LogoURL:                 c.Spec.LogoURL,
	}

	if c.Spec.SaaSApp != nil {
		saas := c.Spec.SaaSApp
		authType := saas.AuthType
		if authType == "" {
			authType = "oidc"
		}

		grantTypes := make([]string, len(saas.GrantTypes))
		copy(grantTypes, saas.GrantTypes)
		if len(grantTypes) == 0 {
			grantTypes = []string{"authorization_code"}
		}

		scopes := make([]string, len(saas.Scopes))
		copy(scopes, saas.Scopes)
		if len(scopes) == 0 {
			scopes = []string{"openid", "email", "profile"}
		}

		redirectURIs := make([]string, len(saas.RedirectURIs))
		copy(redirectURIs, saas.RedirectURIs)

		cfSaaS := &cftypes.SaaSApp{
			AuthType:                     authType,
			RedirectURIs:                 redirectURIs,
			GrantTypes:                   grantTypes,
			Scopes:                       scopes,
			AppLauncherURL:               saas.AppLauncherURL,
			AccessTokenLifetime:          saas.AccessTokenLifetime,
			AllowPKCEWithoutClientSecret: saas.AllowPKCEWithoutClientSecret,
			GroupFilterRegex:             saas.GroupFilterRegex,
		}

		if saas.RefreshTokenOptions != nil {
			cfSaaS.RefreshTokenOptions = &cftypes.OIDCRefreshTokenOptions{
				Lifetime: saas.RefreshTokenOptions.Lifetime,
			}
		}

		if saas.HybridAndImplicitOptions != nil {
			cfSaaS.HybridAndImplicitOptions = &cftypes.OIDCHybridAndImplicitOptions{
				ReturnIDTokenFromAuthorizationEndpoint:     saas.HybridAndImplicitOptions.ReturnIDTokenFromAuthorizationEndpoint,
				ReturnAccessTokenFromAuthorizationEndpoint: saas.HybridAndImplicitOptions.ReturnAccessTokenFromAuthorizationEndpoint,
			}
		}

		if len(saas.CustomClaims) > 0 {
			claims := make([]cftypes.OIDCCustomClaim, 0, len(saas.CustomClaims))
			for _, cl := range saas.CustomClaims {
				cfClaim := cftypes.OIDCCustomClaim{
					Name:     cl.Name,
					Required: cl.Required,
					Scope:    cl.Scope,
				}
				if cl.Source != nil {
					src := &cftypes.OIDCCustomClaimSource{
						Name: cl.Source.Name,
					}
					if len(cl.Source.NameByIdP) > 0 {
						src.NameByIdP = make(map[string]string, len(cl.Source.NameByIdP))
						for k, v := range cl.Source.NameByIdP {
							src.NameByIdP[k] = v
						}
					}
					cfClaim.Source = src
				}
				claims = append(claims, cfClaim)
			}
			cfSaaS.CustomClaims = claims
		}

		app.SaaSApp = cfSaaS
	}

	return app
}

// +kubebuilder:object:root=true

// CloudflareAccessApplicationList contains a list of CloudflareAccessApplication.
type CloudflareAccessApplicationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CloudflareAccessApplication `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CloudflareAccessApplication{}, &CloudflareAccessApplicationList{})
}
