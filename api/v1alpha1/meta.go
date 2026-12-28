package v1alpha1

// nolint: gosec
const (
	AnnotationClientIDKey      = "cloudflare.zelic.io/client-id-key"
	AnnotationClientSecretKey  = "cloudflare.zelic.io/client-secret-key"
	AnnotationTokenIDKey       = "cloudflare.zelic.io/token-id-key"
	AnnotationApplicationIDKey = "cloudflare.zelic.io/application-id-key"
	AnnotationIssuerKey        = "cloudflare.zelic.io/issuer-key"
	AnnotationDiscoveryURLKey  = "cloudflare.zelic.io/discovery-url-key"
	LabelOwnedBy               = "cloudflare.zelic.io/owned-by"
	LabelOwnedByKind           = "cloudflare.zelic.io/owned-by-kind"
	FinalizerDeletion          = "cloudflare.zelic.io/finalizer"
	AnnotationPreventDestroy   = "cloudflare.zelic.io/prevent-destroy"
)
