package cfcollections

import (
	"reflect"
	"sort"
	"strings"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
)

func AccessAppEqual(first cftypes.AccessApplication, second cftypes.AccessApplication) bool {
	allowedIdpsEqual := (len(first.AllowedIdps) == 0 && len(second.AllowedIdps) == 0) ||
		reflect.DeepEqual(first.AllowedIdps, second.AllowedIdps)

	if first.Type == cftypes.AccessApplicationTypeSaaS || second.Type == cftypes.AccessApplicationTypeSaaS {
		return strings.TrimSpace(first.Name) == strings.TrimSpace(second.Name) &&
			first.Type == second.Type &&
			reflect.DeepEqual(first.AppLauncherVisible, second.AppLauncherVisible) &&
			reflect.DeepEqual(first.AutoRedirectToIdentity, second.AutoRedirectToIdentity) &&
			reflect.DeepEqual(first.LogoURL, second.LogoURL) &&
			allowedIdpsEqual &&
			saasAppEqual(first.SaaSApp, second.SaaSApp)
	}

	return strings.TrimSpace(first.Name) == strings.TrimSpace(second.Name) &&
		strings.TrimSpace(first.Domain) == strings.TrimSpace(second.Domain) &&
		first.Type == second.Type &&
		reflect.DeepEqual(first.AppLauncherVisible, second.AppLauncherVisible) &&
		reflect.DeepEqual(first.AutoRedirectToIdentity, second.AutoRedirectToIdentity) &&
		reflect.DeepEqual(first.EnableBindingCookie, second.EnableBindingCookie) &&
		reflect.DeepEqual(first.HttpOnlyCookieAttribute, second.HttpOnlyCookieAttribute) &&
		reflect.DeepEqual(first.LogoURL, second.LogoURL) &&
		strings.TrimSpace(first.SessionDuration) == strings.TrimSpace(second.SessionDuration) &&
		allowedIdpsEqual
}

func stringSetEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}

	setA := make(map[string]struct{}, len(a))
	for _, s := range a {
		setA[s] = struct{}{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, s := range b {
		setB[s] = struct{}{}
	}

	return reflect.DeepEqual(setA, setB)
}

func boolValue(b *bool) bool {
	return b != nil && *b
}

func refreshTokenOptionsEqual(a, b *cftypes.OIDCRefreshTokenOptions) bool {
	var lifeA, lifeB string
	if a != nil {
		lifeA = strings.TrimSpace(a.Lifetime)
	}
	if b != nil {
		lifeB = strings.TrimSpace(b.Lifetime)
	}

	return lifeA == lifeB
}

func hybridAndImplicitOptionsEqual(a, b *cftypes.OIDCHybridAndImplicitOptions) bool {
	var idA, accessA, idB, accessB bool
	if a != nil {
		idA = boolValue(a.ReturnIDTokenFromAuthorizationEndpoint)
		accessA = boolValue(a.ReturnAccessTokenFromAuthorizationEndpoint)
	}
	if b != nil {
		idB = boolValue(b.ReturnIDTokenFromAuthorizationEndpoint)
		accessB = boolValue(b.ReturnAccessTokenFromAuthorizationEndpoint)
	}

	return idA == idB && accessA == accessB
}

func normalizeCustomClaims(claims []cftypes.OIDCCustomClaim) []cftypes.OIDCCustomClaim {
	out := make([]cftypes.OIDCCustomClaim, len(claims))
	for i, cl := range claims {
		req := boolValue(cl.Required)
		norm := cftypes.OIDCCustomClaim{
			Name:     cl.Name,
			Required: &req,
			Scope:    cl.Scope,
		}
		if cl.Source != nil {
			src := &cftypes.OIDCCustomClaimSource{
				Name: cl.Source.Name,
			}
			if len(cl.Source.NameByIdP) > 0 {
				src.NameByIdP = cl.Source.NameByIdP
			}
			norm.Source = src
		}
		out[i] = norm
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})

	return out
}

func customClaimsEqual(a, b []cftypes.OIDCCustomClaim) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}

	return reflect.DeepEqual(normalizeCustomClaims(a), normalizeCustomClaims(b))
}

func saasAppEqual(first, second *cftypes.SaaSApp) bool {
	if first == nil && second == nil {
		return true
	}
	if first == nil || second == nil {
		return false
	}

	authA := strings.TrimSpace(first.AuthType)
	if authA == "" {
		authA = "oidc"
	}
	authB := strings.TrimSpace(second.AuthType)
	if authB == "" {
		authB = "oidc"
	}

	lifeA := strings.TrimSpace(first.AccessTokenLifetime)
	lifeB := strings.TrimSpace(second.AccessTokenLifetime)
	lifetimeEqual := lifeA == "" || lifeB == "" || lifeA == lifeB

	return authA == authB &&
		strings.TrimSpace(first.AppLauncherURL) == strings.TrimSpace(second.AppLauncherURL) &&
		strings.TrimSpace(first.GroupFilterRegex) == strings.TrimSpace(second.GroupFilterRegex) &&
		lifetimeEqual &&
		boolValue(first.AllowPKCEWithoutClientSecret) == boolValue(second.AllowPKCEWithoutClientSecret) &&
		stringSetEqual(first.RedirectURIs, second.RedirectURIs) &&
		stringSetEqual(first.GrantTypes, second.GrantTypes) &&
		stringSetEqual(first.Scopes, second.Scopes) &&
		refreshTokenOptionsEqual(first.RefreshTokenOptions, second.RefreshTokenOptions) &&
		hybridAndImplicitOptionsEqual(first.HybridAndImplicitOptions, second.HybridAndImplicitOptions) &&
		customClaimsEqual(first.CustomClaims, second.CustomClaims)
}
