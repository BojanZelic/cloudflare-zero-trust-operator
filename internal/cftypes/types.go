package cftypes

import (
	"time"

	"github.com/cloudflare/cloudflare-go/v6/zero_trust"
)

type AccessApplicationType = zero_trust.ApplicationType

const (
	AccessApplicationTypeSelfHosted AccessApplicationType = zero_trust.ApplicationTypeSelfHosted
	AccessApplicationTypeSaaS       AccessApplicationType = zero_trust.ApplicationTypeSaaS
)

// OIDCRefreshTokenOptions configures refresh token lifetime for an OIDC SaaS app.
type OIDCRefreshTokenOptions struct {
	Lifetime string
}

// OIDCHybridAndImplicitOptions configures hybrid and implicit OIDC flow options.
type OIDCHybridAndImplicitOptions struct {
	ReturnIDTokenFromAuthorizationEndpoint     *bool
	ReturnAccessTokenFromAuthorizationEndpoint *bool
}

// OIDCCustomClaimSource specifies the IdP claim source for a custom claim.
type OIDCCustomClaimSource struct {
	Name      string
	NameByIdP map[string]string
}

// OIDCCustomClaim represents a custom OIDC claim.
type OIDCCustomClaim struct {
	Name     string
	Required *bool
	Scope    string
	Source   *OIDCCustomClaimSource
}

// SaaSApp holds both user-configured and Cloudflare-returned SaaS application fields.
type SaaSApp struct {
	AuthType                     string
	RedirectURIs                 []string
	GrantTypes                   []string
	Scopes                       []string
	AppLauncherURL               string
	AccessTokenLifetime          string
	AllowPKCEWithoutClientSecret *bool
	GroupFilterRegex             string
	RefreshTokenOptions          *OIDCRefreshTokenOptions
	HybridAndImplicitOptions     *OIDCHybridAndImplicitOptions
	CustomClaims                 []OIDCCustomClaim

	// Read-only fields returned by Cloudflare.
	ClientID     string
	ClientSecret string
	PublicKey    string
}

type AccessApplication struct {
	ID                      string
	Name                    string
	Domain                  string
	Type                    AccessApplicationType
	AppLauncherVisible      *bool
	AllowedIdps             []string
	AutoRedirectToIdentity  *bool
	SessionDuration         string
	EnableBindingCookie     *bool
	HttpOnlyCookieAttribute *bool
	LogoURL                 string
	SaaSApp                 *SaaSApp
	CreatedAt               *time.Time
	UpdatedAt               *time.Time
	PolicyIDs               []string
}

type AccessGroup struct {
	ID        string
	Name      string
	Include   []interface{}
	Exclude   []interface{}
	Require   []interface{}
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

type AccessPolicy struct {
	ID                           string
	Name                         string
	Precedence                   int
	Decision                     string
	Include                      []interface{}
	Exclude                      []interface{}
	Require                      []interface{}
	Reusable                     bool
	Referenced                   bool
	AppCount                     int64
	IsolationRequired            *bool
	SessionDuration              *string
	PurposeJustificationRequired *bool
	PurposeJustificationPrompt   *string
	ApprovalRequired             *bool
	CreatedAt                    *time.Time
	UpdatedAt                    *time.Time
}

type AccessServiceToken struct {
	ID        string
	Name      string
	ClientID  string
	Duration  string
	CreatedAt *time.Time
	UpdatedAt *time.Time
	ExpiresAt *time.Time
}
