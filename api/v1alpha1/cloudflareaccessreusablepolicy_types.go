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
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// CloudflareAccessReusablePolicySpec defines the desired state of CloudflareAccessReusablePolicy.
type CloudflareAccessReusablePolicySpec struct {
	// Name of the Cloudflare Access Reusable Policy
	Name string `json:"name"`

	// Decision ex: allow, deny, non_identity, bypass - defaults to allow
	// +optional
	// +kubebuilder:default=allow
	// +kubebuilder:validation:Enum=allow;deny;non_identity;bypass
	Decision string `json:"decision,omitempty"`

	// Rules evaluated with an OR logical operator. A user needs to meet only one of the Include rules.
	Include []CloudFlareAccessGroupRule `json:"include,omitempty"`

	// Rules evaluated with an AND logical operator. To match the policy, a user must meet all of the Require rules.
	// +optional
	Require []CloudFlareAccessGroupRule `json:"require,omitempty"`

	// Rules evaluated with a NOT logical operator. To match the policy, a user cannot meet any of the Exclude rules.
	// +optional
	Exclude []CloudFlareAccessGroupRule `json:"exclude,omitempty"`

	// The amount of time that tokens issued for the application will be valid. Must be in the format `300ms` or `2h45m`.
	// +optional
	SessionDuration *string `json:"sessionDuration,omitempty"`

	// Require this application to be served in an isolated browser for users matching this policy.
	// +optional
	IsolationRequired *bool `json:"isolationRequired,omitempty"`

	// Require users to enter a justification when they log in to the application.
	// +optional
	PurposeJustificationRequired *bool `json:"purposeJustificationRequired,omitempty"`

	// A custom message that will appear on the purpose justification screen.
	// +optional
	PurposeJustificationPrompt *string `json:"purposeJustificationPrompt,omitempty"`

	// Requires the user to request access from an administrator at the start of each session.
	// +optional
	ApprovalRequired *bool `json:"approvalRequired,omitempty"`
}

func (c CloudflareAccessReusablePolicySpec) GetInclude() []CloudFlareAccessGroupRule {
	return c.Include
}

func (c CloudflareAccessReusablePolicySpec) GetExclude() []CloudFlareAccessGroupRule {
	return c.Exclude
}

func (c CloudflareAccessReusablePolicySpec) GetRequire() []CloudFlareAccessGroupRule {
	return c.Require
}

// CloudflareAccessReusablePolicyStatus defines the observed state of CloudflareAccessReusablePolicy.
type CloudflareAccessReusablePolicyStatus struct {
	// AccessPolicyID is the ID of the reusable policy in Cloudflare
	AccessPolicyID string `json:"accessPolicyId,omitempty"`

	// Creation timestamp of the resource in Cloudflare
	CreatedAt metav1.Time `json:"createdAt,omitempty"`

	// Updated timestamp of the resource in Cloudflare
	UpdatedAt metav1.Time `json:"updatedAt,omitempty"`

	// Conditions store the status conditions of the CloudflareAccessReusablePolicy
	// +operator-sdk:csv:customresourcedefinitions:type=status
	Conditions []metav1.Condition `json:"conditions,omitempty" patchMergeKey:"type" patchStrategy:"merge" protobuf:"bytes,1,rep,name=conditions"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// CloudflareAccessReusablePolicy is the Schema for the cloudflareaccessreusablepolicies API.
type CloudflareAccessReusablePolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CloudflareAccessReusablePolicySpec   `json:"spec,omitempty"`
	Status CloudflareAccessReusablePolicyStatus `json:"status,omitempty"`
}

func (c *CloudflareAccessReusablePolicy) GetType() string {
	return "CloudflareAccessReusablePolicy"
}

func (c *CloudflareAccessReusablePolicy) GetID() string {
	return c.Status.AccessPolicyID
}

func (c *CloudflareAccessReusablePolicy) UnderDeletion() bool {
	return !c.ObjectMeta.DeletionTimestamp.IsZero()
}

func (c *CloudflareAccessReusablePolicy) ToCloudflare() cftypes.AccessPolicy {
	decision := c.Spec.Decision
	if decision == "" {
		decision = "allow"
	}

	policy := cftypes.AccessPolicy{
		ID:                           c.Status.AccessPolicyID,
		Name:                         c.Spec.Name,
		Decision:                     decision,
		Reusable:                     true,
		CreatedAt:                    &c.Status.CreatedAt.Time,
		UpdatedAt:                    &c.Status.UpdatedAt.Time,
		SessionDuration:              c.Spec.SessionDuration,
		IsolationRequired:            c.Spec.IsolationRequired,
		PurposeJustificationRequired: c.Spec.PurposeJustificationRequired,
		PurposeJustificationPrompt:   c.Spec.PurposeJustificationPrompt,
		ApprovalRequired:             c.Spec.ApprovalRequired,
		Include:                      make([]interface{}, 0),
		Exclude:                      make([]interface{}, 0),
		Require:                      make([]interface{}, 0),
	}

	managedCRFields := CloudFlareAccessGroupRuleGroups{
		c.Spec.Include,
		c.Spec.Exclude,
		c.Spec.Require,
	}

	managedCFFields := []*[]interface{}{
		&policy.Include,
		&policy.Exclude,
		&policy.Require,
	}

	managedCRFields.TransformCloudflareRuleFields(managedCFFields)

	return policy
}

// +kubebuilder:object:root=true

// CloudflareAccessReusablePolicyList contains a list of CloudflareAccessReusablePolicy.
type CloudflareAccessReusablePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CloudflareAccessReusablePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CloudflareAccessReusablePolicy{}, &CloudflareAccessReusablePolicyList{})
}
