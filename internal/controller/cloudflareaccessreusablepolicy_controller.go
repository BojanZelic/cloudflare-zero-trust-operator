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

package controller

import (
	"context"
	"time"

	v1alpha1 "github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/config"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/ctrlhelper"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/services"
	"github.com/pkg/errors"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logger "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

const policyInUseRequeueDelay = 5 * time.Second

// CloudflareAccessReusablePolicyReconciler reconciles a CloudflareAccessReusablePolicy object.
type CloudflareAccessReusablePolicyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Helper *ctrlhelper.ControllerHelper
}

// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessreusablepolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessreusablepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessreusablepolicies/finalizers,verbs=update

//nolint:cyclop,gocognit,gocyclo
func (r *CloudflareAccessReusablePolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var err error
	var existingCfPolicy *cftypes.AccessPolicy
	var api *cfapi.API

	log := logger.FromContext(ctx).WithName("CloudflareAccessReusablePolicyController")

	policy := &v1alpha1.CloudflareAccessReusablePolicy{}

	if err = r.Client.Get(ctx, req.NamespacedName, policy); err != nil {
		if k8serrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		log.Error(err, "Failed to get CloudflareAccessReusablePolicy", "CloudflareAccessReusablePolicy.Name", req.Name)

		return ctrl.Result{}, errors.Wrap(err, "Failed to get CloudflareAccessReusablePolicy")
	}

	cfConfig := config.ParseCloudflareConfig(policy)
	validConfig, err := cfConfig.IsValid()
	if !validConfig {
		return ctrl.Result{}, errors.Wrap(err, "invalid config")
	}

	api, err = cfapi.New(cfConfig.APIToken, cfConfig.APIKey, cfConfig.APIEmail, cfConfig.AccountID)
	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "unable to initialize cloudflare object")
	}

	continueReconciliation, err := r.Helper.ReconcileDeletion(ctx, api, policy)
	if err != nil {
		var inUseErr *ctrlhelper.PolicyInUseError
		if errors.As(err, &inUseErr) {
			log.Info("preventing deletion of reusable policy still in use in Cloudflare", "policyId", inUseErr.PolicyID, "appCount", inUseErr.AppCount)

			if _, statusErr := controllerutil.CreateOrPatch(ctx, r.Client, policy, func() error {
				meta.SetStatusCondition(&policy.Status.Conditions, metav1.Condition{
					Type:    statusAvailable,
					Status:  metav1.ConditionFalse,
					Reason:  "PolicyInUse",
					Message: inUseErr.Error(),
				})

				return nil
			}); statusErr != nil {
				log.Error(statusErr, "Failed to update CloudflareAccessReusablePolicy status")
			}

			return ctrl.Result{RequeueAfter: policyInUseRequeueDelay}, nil
		}

		log.Error(err, "unable to reconcile deletion for reusable policy")

		return ctrl.Result{}, errors.Wrap(err, "unable to reconcile deletion")
	}
	if !continueReconciliation {
		return ctrl.Result{}, nil
	}

	if _, err = controllerutil.CreateOrPatch(ctx, r.Client, policy, func() error {
		if len(policy.Status.Conditions) == 0 {
			meta.SetStatusCondition(&policy.Status.Conditions, metav1.Condition{
				Type:    statusAvailable,
				Status:  metav1.ConditionUnknown,
				Reason:  "Reconciling",
				Message: "CloudflareAccessReusablePolicy is reconciling",
			})
		}

		return nil
	}); err != nil {
		return ctrl.Result{}, errors.Wrap(err, "Failed to update CloudflareAccessReusablePolicy status")
	}

	apService := &services.AccessPolicyService{
		Client: r.Client,
		Log:    log,
	}

	if err := apService.PopulateAccessPolicyReferences(ctx, []services.AccessPolicyList{policy.Spec}); err != nil {
		if _, statusErr := controllerutil.CreateOrPatch(ctx, r.Client, policy, func() error {
			meta.SetStatusCondition(&policy.Status.Conditions, metav1.Condition{
				Type:    statusDegrated,
				Status:  metav1.ConditionFalse,
				Reason:  "InvalidReference",
				Message: err.Error(),
			})

			return nil
		}); statusErr != nil {
			return ctrl.Result{}, errors.Wrap(statusErr, "Failed to update CloudflareAccessReusablePolicy status")
		}

		log.Info("failed to resolve references for reusable policy", "error", err.Error())

		// don't requeue
		return ctrl.Result{}, nil
	}

	if policy.Status.AccessPolicyID == "" {
		cfPolicies, listErr := api.AccountAccessPolicies(ctx)
		if listErr != nil {
			return ctrl.Result{}, errors.Wrap(listErr, "unable to list account access policies")
		}
		existingCfPolicy = cfPolicies.GetByName(policy.Spec.Name)
		if existingCfPolicy != nil {
			log.Info("reusable policy already exists. importing...", "policy", existingCfPolicy.Name, "policyID", existingCfPolicy.ID)
			if err = r.ReconcileStatus(ctx, existingCfPolicy, policy, false); err != nil {
				return ctrl.Result{}, errors.Wrap(err, "unable to update reusable policy status")
			}
		}
	} else {
		cfPolicy, getErr := api.GetAccessPolicy(ctx, policy.Status.AccessPolicyID)
		if getErr != nil {
			if cfapi.IsNotFoundError(getErr) {
				log.Info("reusable policy not found - recreating...", "accessPolicyID", policy.Status.AccessPolicyID)
				policy.Status.AccessPolicyID = ""
			} else {
				return ctrl.Result{}, errors.Wrap(getErr, "unable to get reusable policy")
			}
		} else {
			existingCfPolicy = &cfPolicy
		}
	}

	desired := policy.ToCloudflare()

	if existingCfPolicy == nil {
		created, createErr := api.CreateAccessPolicy(ctx, desired)
		if createErr != nil {
			return ctrl.Result{}, errors.Wrap(createErr, "unable to create reusable policy")
		}
		if err = r.ReconcileStatus(ctx, &created, policy, true); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to set reusable policy status")
		}
		existingCfPolicy = &created
		desired = policy.ToCloudflare()
	}

	if !cfcollections.AccessPolicyContentEqual(existingCfPolicy, &desired) {
		log.Info(desired.Name + " has changed, updating...")

		desired.ID = existingCfPolicy.ID
		updated, updateErr := api.UpdateAccessPolicy(ctx, desired)
		if updateErr != nil {
			return ctrl.Result{}, errors.Wrap(updateErr, "unable to update reusable policy")
		}
		if err = r.ReconcileStatus(ctx, &updated, policy, true); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to refresh reusable policy status")
		}
	}

	if _, err = controllerutil.CreateOrPatch(ctx, r.Client, policy, func() error {
		meta.SetStatusCondition(&policy.Status.Conditions, metav1.Condition{
			Type:    statusAvailable,
			Status:  metav1.ConditionTrue,
			Reason:  "Reconciling",
			Message: "CloudflareAccessReusablePolicy Reconciled Successfully",
		})

		return nil
	}); err != nil {
		return ctrl.Result{}, errors.Wrap(err, "Failed to update CloudflareAccessReusablePolicy status")
	}

	log.Info("reconciled successfully")

	return ctrl.Result{}, nil
}

// ReconcileStatus persists the Cloudflare reusable policy ID and timestamps on status.
func (r *CloudflareAccessReusablePolicyReconciler) ReconcileStatus(
	ctx context.Context,
	cfPolicy *cftypes.AccessPolicy,
	k8sPolicy *v1alpha1.CloudflareAccessReusablePolicy,
	forceUpdate bool,
) error {
	if cfPolicy == nil {
		return nil
	}

	if !forceUpdate && k8sPolicy.Status.AccessPolicyID != "" {
		return nil
	}

	policy := k8sPolicy.DeepCopy()

	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, policy, func() error {
		policy.Status.AccessPolicyID = cfPolicy.ID
		if cfPolicy.CreatedAt != nil {
			policy.Status.CreatedAt = metav1.NewTime(*cfPolicy.CreatedAt)
		}
		if cfPolicy.UpdatedAt != nil {
			policy.Status.UpdatedAt = metav1.NewTime(*cfPolicy.UpdatedAt)
		}

		return nil
	}); err != nil {
		return errors.Wrap(err, "Failed to update CloudflareAccessReusablePolicy status")
	}

	k8sPolicy.Status = policy.Status

	return nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *CloudflareAccessReusablePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	//nolint:wrapcheck
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.CloudflareAccessReusablePolicy{}, builder.WithPredicates(predicate.Or(
			predicate.GenerationChangedPredicate{},
			predicate.Funcs{
				UpdateFunc: func(e event.UpdateEvent) bool {
					if e.ObjectOld == nil || e.ObjectNew == nil {
						return false
					}
					if e.ObjectOld.GetDeletionTimestamp().IsZero() && !e.ObjectNew.GetDeletionTimestamp().IsZero() {
						return true
					}
					oldVal := e.ObjectOld.GetAnnotations()[v1alpha1.AnnotationPreventDestroy]
					newVal := e.ObjectNew.GetAnnotations()[v1alpha1.AnnotationPreventDestroy]

					return oldVal != newVal
				},
			},
		))).
		Complete(r)
}
