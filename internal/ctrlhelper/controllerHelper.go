package ctrlhelper

import (
	"context"
	"fmt"
	"strconv"

	"github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logger "sigs.k8s.io/controller-runtime/pkg/log"
)

// PolicyInUseError indicates a CloudflareAccessReusablePolicy cannot be deleted because it is still referenced in Cloudflare.
type PolicyInUseError struct {
	PolicyID string
	AppCount int64
}

func (e *PolicyInUseError) Error() string {
	return fmt.Sprintf("cannot delete reusable policy %s: still referenced by %d Cloudflare Access application(s)", e.PolicyID, e.AppCount)
}

type ControllerHelper struct {
	R client.Client
}

func isPreventDestroy(c CloudflareCR) bool {
	annotations := c.GetAnnotations()
	if annotationPreventDestroy, ok := annotations[v1alpha1.AnnotationPreventDestroy]; ok {
		preventDestroy, _ := strconv.ParseBool(annotationPreventDestroy)

		return preventDestroy
	}

	return false
}

func (h *ControllerHelper) EnsureFinalizer(ctx context.Context, c CloudflareCR) error {
	log := logger.FromContext(ctx).WithName("finalizerHelper::CloudflareAccessGroupController")

	preventDestroy := isPreventDestroy(c)

	if preventDestroy && controllerutil.ContainsFinalizer(c, v1alpha1.FinalizerDeletion) {
		controllerutil.RemoveFinalizer(c, v1alpha1.FinalizerDeletion)
		if err := h.R.Update(ctx, c); err != nil {
			log.Error(err, "unable to remove finalizer")

			return errors.Wrap(err, "unable to remove finalizer")
		}
	} else if !preventDestroy && !controllerutil.ContainsFinalizer(c, v1alpha1.FinalizerDeletion) {
		controllerutil.AddFinalizer(c, v1alpha1.FinalizerDeletion)
		if err := h.R.Update(ctx, c); err != nil {
			log.Error(err, "unable to add finalizer")

			return errors.Wrap(err, "unable to add finalizer")
		}
	}

	return nil
}

//nolint:cyclop,gocognit
func (h *ControllerHelper) ReconcileDeletion(ctx context.Context, api *cfapi.API, k8sCR CloudflareCR) (bool, error) {
	log := logger.FromContext(ctx).WithName("finalizerHelper::ReconcileDeletion").WithValues(
		"type", k8sCR.GetType(),
		"name", k8sCR.GetName(),
		"namespace", k8sCR.GetNamespace(),
	)

	// examine DeletionTimestamp to determine if object is under deletion
	if !k8sCR.UnderDeletion() {
		if err := h.EnsureFinalizer(ctx, k8sCR); err != nil {
			return false, errors.Wrap(err, "unable to reconcile finalizer")
		}

		return true, nil
	}

	// The object is being deleted
	//nolint:nestif
	if controllerutil.ContainsFinalizer(k8sCR, v1alpha1.FinalizerDeletion) {
		preventDestroy := isPreventDestroy(k8sCR)

		// our finalizer is present, so lets handle any external dependency
		if !preventDestroy && k8sCR.GetID() != "" {
			log.Info("will remove resource in Cloudflare")
			var err error

			switch res := k8sCR.(type) {
			case *v1alpha1.CloudflareAccessApplication:
				managedSet := make(map[string]struct{}, len(res.Status.ManagedPolicyIDs))
				for _, id := range res.Status.ManagedPolicyIDs {
					if id != "" {
						managedSet[id] = struct{}{}
					}
				}
				legacyFallback := len(res.Status.ManagedPolicyIDs) == 0 && len(res.Status.ReferencedPolicyIDs) == 0 && !res.Spec.Policies.HasReferences()
				protectedIDs := make(map[string]struct{}, len(res.Status.ReferencedPolicyIDs))
				for _, id := range res.Status.ReferencedPolicyIDs {
					if id != "" {
						protectedIDs[id] = struct{}{}
					}
				}
				var reusableList v1alpha1.CloudflareAccessReusablePolicyList
				if listErr := h.R.List(ctx, &reusableList); listErr == nil {
					for i := range reusableList.Items {
						if pid := reusableList.Items[i].Status.AccessPolicyID; pid != "" {
							protectedIDs[pid] = struct{}{}
						}
					}
				} else if !meta.IsNoMatchError(listErr) {
					return false, errors.Wrap(listErr, "unable to list CloudflareAccessReusablePolicy resources")
				}
				err = api.DeleteAccessApplicationWithManagedPolicies(ctx, res.GetID(), managedSet, legacyFallback, protectedIDs)
			case *v1alpha1.CloudflareAccessGroup:
				err = api.DeleteAccessGroup(ctx, res.GetID())
			case *v1alpha1.CloudflareAccessReusablePolicy:
				polInfo, getErr := api.GetAccessPolicy(ctx, res.GetID())
				if getErr != nil {
					if cfapi.IsNotFoundError(getErr) {
						err = getErr
					} else {
						log.Error(getErr, "unable to inspect reusable policy before deletion")

						return false, errors.Wrap(getErr, "unable to inspect reusable policy before deletion")
					}
				} else if polInfo.AppCount > 0 {
					return false, &PolicyInUseError{
						PolicyID: res.GetID(),
						AppCount: polInfo.AppCount,
					}
				} else {
					err = api.DeleteAccessPolicy(ctx, res.GetID())
				}
			case *v1alpha1.CloudflareServiceToken:
				err = api.DeleteAccessServiceToken(ctx, res.GetID())
			default:
				return false, errors.Errorf("unknown type %T", k8sCR)
			}

			if err != nil {
				if cfapi.IsNotFoundError(err) {
					log.Info("unable to remove resource from cloudflare - appears to be already deleted")
				} else {
					log.Error(err, "unable to delete")

					return false, errors.Wrap(err, "unable to delete")
				}
			} else {
				log.Info("resource removed in Cloudflare")
			}
		} else if preventDestroy {
			log.Info("prevent-destroy annotation is set - skipping Cloudflare deletion")
		}

		// remove our finalizer from the list and update it.
		controllerutil.RemoveFinalizer(k8sCR, v1alpha1.FinalizerDeletion)
		if err := h.R.Update(ctx, k8sCR); err != nil {
			log.Error(err, "unable to remove finalizer")

			return false, errors.Wrap(err, "unable to remove finalizer")
		}
	}

	// Stop reconciliation as the item is being deleted
	log.Info("destroyed successfully")

	return false, nil
}
