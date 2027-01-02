package services

import (
	"context"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/go-logr/logr"
	"github.com/pkg/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type AccessPolicyService struct {
	Client client.Client
	Log    logr.Logger
}

type AccessPolicyList interface {
	GetInclude() []v1alpha1.CloudFlareAccessGroupRule
	GetExclude() []v1alpha1.CloudFlareAccessGroupRule
	GetRequire() []v1alpha1.CloudFlareAccessGroupRule
}

func ToAccessPolicyList(abs v1alpha1.CloudflareAccessPolicyList) []AccessPolicyList {
	result := make([]AccessPolicyList, 0, len(abs))
	for _, policy := range abs {
		result = append(result, policy)
	}

	return result
}

// PopulateApplicationPolicyReferences resolves reusable policy references (valueFrom)
// as well as inline AccessGroup and ServiceToken references on a deep copy of policies.
func (s *AccessPolicyService) PopulateApplicationPolicyReferences(
	ctx context.Context,
	defaultNamespace string,
	policies v1alpha1.CloudflareAccessPolicyList,
) (v1alpha1.CloudflareAccessPolicyList, error) {
	resolved := make(v1alpha1.CloudflareAccessPolicyList, len(policies))
	for i := range policies {
		resolved[i] = *policies[i].DeepCopy()

		if resolved[i].ValueFrom != nil {
			nn := resolved[i].ValueFrom.ToNamespacedName(defaultNamespace)
			reusablePolicy := &v1alpha1.CloudflareAccessReusablePolicy{}
			if err := s.Client.Get(ctx, nn, reusablePolicy); err != nil {
				return nil, errors.Wrapf(err, "unable to reference CloudflareAccessReusablePolicy %s - %s", nn.Name, nn.Namespace)
			}
			if reusablePolicy.Status.AccessPolicyID == "" {
				return nil, errors.Errorf("CloudflareAccessReusablePolicy %s - %s is not ready yet (missing accessPolicyId)", nn.Name, nn.Namespace)
			}
			resolved[i].Value = reusablePolicy.Status.AccessPolicyID

			continue
		}

		if resolved[i].Value != "" {
			continue
		}

		if err := s.PopulateAccessPolicyReferences(ctx, []AccessPolicyList{resolved[i]}); err != nil {
			return nil, err
		}
	}

	return resolved, nil
}

// nolint: gocognit
func (s *AccessPolicyService) PopulateAccessPolicyReferences(ctx context.Context, policyList []AccessPolicyList) error {
	for _, policy := range policyList {
		include := policy.GetInclude()
		exclude := policy.GetExclude()
		require := policy.GetRequire()

		managedCRFields := []*[]v1alpha1.CloudFlareAccessGroupRule{
			&include,
			&exclude,
			&require,
		}

		for _, fields := range managedCRFields {
			for j, field := range *fields {
				for k, token := range field.AccessGroups {
					if token.ValueFrom != nil {
						accessGroup := &v1alpha1.CloudflareAccessGroup{}
						if err := s.Client.Get(ctx, token.ValueFrom.ToNamespacedName(), accessGroup); err != nil {
							return errors.Wrapf(err, "unable to reference CloudflareAccessGroup %s - %s", token.ValueFrom.Name, token.ValueFrom.Namespace)
						}
						if accessGroup.Status.AccessGroupID == "" {
							return errors.Errorf("CloudflareAccessGroup %s - %s is not ready yet (missing accessGroupId)", token.ValueFrom.Name, token.ValueFrom.Namespace)
						}

						(*fields)[j].AccessGroups[k].Value = accessGroup.Status.AccessGroupID
					}
				}

				for k, token := range field.ServiceToken {
					if token.ValueFrom != nil {
						serviceToken := &v1alpha1.CloudflareServiceToken{}
						if err := s.Client.Get(ctx, token.ValueFrom.ToNamespacedName(), serviceToken); err != nil {
							return errors.Wrapf(err, "unable to reference CloudflareServiceToken %s - %s", token.ValueFrom.Name, token.ValueFrom.Namespace)
						}
						if serviceToken.Status.ServiceTokenID == "" {
							return errors.Errorf("CloudflareServiceToken %s - %s is not ready yet (missing serviceTokenId)", token.ValueFrom.Name, token.ValueFrom.Namespace)
						}

						(*fields)[j].ServiceToken[k].Value = serviceToken.Status.ServiceTokenID
					}
				}
			}
		}
	}

	return nil
}
