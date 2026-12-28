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
	"fmt"
	"reflect"

	v1alpha1 "github.com/bojanzelic/cloudflare-zero-trust-operator/api/v1alpha1"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfapi"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cfcollections"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/cftypes"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/config"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/ctrlhelper"
	"github.com/bojanzelic/cloudflare-zero-trust-operator/internal/services"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logger "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// CloudflareAccessApplicationReconciler reconciles a CloudflareAccessApplication object.
type CloudflareAccessApplicationReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Helper *ctrlhelper.ControllerHelper
}

const (
	// statusAvailable represents the status of the Cloudflare App.
	statusAvailable = "Available"
	// statusDegrated represents the status used when the custom resource is deleted and the finalizer operations are must to occur.
	statusDegrated = "Degraded"
)

// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessapplications,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessapplications/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cloudflare.zelic.io,resources=cloudflareaccessapplications/finalizers,verbs=update

//nolint:cyclop,gocognit,gocyclo
func (r *CloudflareAccessApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var err error
	var existingaccessApp *cftypes.AccessApplication
	var api *cfapi.API

	log := logger.FromContext(ctx).WithName("CloudflareAccessApplicationController::Reconcile")

	app := &v1alpha1.CloudflareAccessApplication{}

	if err = r.Client.Get(ctx, req.NamespacedName, app); err != nil {
		if k8serrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		log.Error(err, "Failed to get CloudflareAccessApplication")

		return ctrl.Result{}, errors.Wrap(err, "Failed to get CloudflareAccessApplication")
	}

	cfConfig := config.ParseCloudflareConfig(app)
	validConfig, err := cfConfig.IsValid()
	if !validConfig {
		return ctrl.Result{}, errors.Wrap(err, "invalid config")
	}

	api, err = cfapi.New(cfConfig.APIToken, cfConfig.APIKey, cfConfig.APIEmail, cfConfig.AccountID)

	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "unable to initialize cloudflare object")
	}

	continueReconcilliation, err := r.Helper.ReconcileDeletion(ctx, api, app)
	if !continueReconcilliation || err != nil {
		if err != nil {
			log.Error(err, "unable to reconcile deletion")
		}

		return ctrl.Result{}, errors.Wrap(err, "unable to reconcile deletion")
	}

	_, err = controllerutil.CreateOrPatch(ctx, r.Client, app, func() error {
		if len(app.Status.Conditions) == 0 {
			meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{Type: statusAvailable, Status: metav1.ConditionUnknown, Reason: "Reconciling", Message: "CloudflareAccessApplication is reconciling"})
		}

		return nil
	})

	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "Failed to update CloudflareAccessApplication status")
	}

	apService := &services.AccessPolicyService{
		Client: r.Client,
		Log:    log,
	}

	if app.IsSaaS() && app.Spec.SaaSApp == nil {
		err := errors.New("spec.saasApp is required when spec.type is saas")
		if _, statusErr := controllerutil.CreateOrPatch(ctx, r.Client, app, func() error {
			meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
				Type:    statusAvailable,
				Status:  metav1.ConditionFalse,
				Reason:  "InvalidSpec",
				Message: err.Error(),
			})

			return nil
		}); statusErr != nil {
			log.Error(statusErr, "Failed to update CloudflareAccessApplication status")
		}

		return ctrl.Result{}, err
	}

	var existingSecret *corev1.Secret
	var existingClientSecret string
	var existingSecretAppID string
	if app.IsSaaS() {
		secretList := &corev1.SecretList{}
		if err := r.Client.List(ctx, secretList,
			client.MatchingLabels{
				v1alpha1.LabelOwnedBy:     app.Name,
				v1alpha1.LabelOwnedByKind: app.GetType(),
			},
			client.InNamespace(app.Namespace),
		); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to list owned SaaS secrets")
		}
		if len(secretList.Items) > 0 {
			existingSecret = &secretList.Items[0]
			if len(secretList.Items) > 1 {
				log.Info("Found multiple secrets with the same owner labels", "owner", app.Name, "kind", app.GetType())
			}

			secretKey := existingSecret.Annotations[v1alpha1.AnnotationClientSecretKey]
			if secretKey == "" {
				secretKey = app.Spec.SaaSApp.SecretTemplate.EffectiveClientSecretKey()
			}
			existingClientSecret = string(existingSecret.Data[secretKey])

			appIDKey := existingSecret.Annotations[v1alpha1.AnnotationApplicationIDKey]
			if appIDKey == "" {
				appIDKey = "applicationId"
			}
			existingSecretAppID = string(existingSecret.Data[appIDKey])
		}
	}

	if app.Status.AccessApplicationID == "" { // nolint
		var accessApp *cftypes.AccessApplication
		if app.IsSaaS() {
			if existingSecretAppID != "" {
				found, getErr := api.AccessApplication(ctx, existingSecretAppID)
				if getErr != nil {
					if !cfapi.IsNotFoundError(getErr) {
						return ctrl.Result{}, errors.Wrap(getErr, "unable to get access application from secret reference")
					}
				} else {
					accessApp = &found
				}
			}
			if accessApp == nil {
				found, findErr := api.FindAccessApplicationByNameAndType(ctx, app.Spec.Name, cftypes.AccessApplicationTypeSaaS)
				if findErr != nil {
					return ctrl.Result{}, errors.Wrap(findErr, "error querying saas application from cloudflare")
				}
				accessApp = found
			}
		} else {
			found, findErr := api.FindAccessApplicationByDomain(ctx, app.Spec.Domain)
			if findErr != nil {
				return ctrl.Result{}, errors.Wrap(findErr, "error querying application app from cloudflare")
			}
			accessApp = found
		}

		existingaccessApp = accessApp

		if err = r.ReconcileStatus(ctx, accessApp, app, nil, "", ""); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "issue updating status")
		}
	} else {
		accessApp, err := api.AccessApplication(ctx, app.Status.AccessApplicationID)
		if err != nil {
			if cfapi.IsNotFoundError(err) {
				log.Info("access application not found - recreating...", "accessApplicationID", app.Status.AccessApplicationID)
				app.Status.AccessApplicationID = ""
			} else {
				return ctrl.Result{}, errors.Wrap(err, "unable to get access application")
			}
		} else {
			existingaccessApp = &accessApp
		}
	}

	saasClientSecret := existingClientSecret
	saasSecretReconciled := false
	if existingaccessApp == nil {
		newApp := app.ToCloudflare()

		log.Info("app is missing - creating...", "name", app.Spec.Name, "domain", app.Spec.Domain, "type", newApp.Type)
		accessapp, err := api.CreateAccessApplication(ctx, newApp)
		existingaccessApp = &accessapp
		if err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to create access application")
		}

		var secretRef *v1alpha1.SaaSSecretRef
		var issuer, discoveryURL string
		if app.IsSaaS() {
			if accessapp.SaaSApp != nil && accessapp.SaaSApp.ClientSecret != "" {
				saasClientSecret = accessapp.SaaSApp.ClientSecret
			}
			// Persist the one-time client_secret and status immediately before reconciling policies.
			secretRef, issuer, discoveryURL, err = r.ReconcileSaaSSecret(ctx, api, app, &accessapp, existingSecret, saasClientSecret)
			if err != nil {
				return ctrl.Result{}, errors.Wrap(err, "unable to reconcile SaaS secret")
			}
			saasSecretReconciled = true
		}

		if err = r.ReconcileStatus(ctx, &accessapp, app, secretRef, issuer, discoveryURL); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "issue updating status")
		}
	}

	if !cfcollections.AccessAppEqual(*existingaccessApp, app.ToCloudflare()) {
		log.Info("app has changed - updating...", "name", app.Spec.Name, "domain", app.Spec.Domain, "type", app.Spec.Type)
		updatedSpec := app.ToCloudflare()
		updatedSpec.PolicyIDs = existingaccessApp.PolicyIDs
		accessapp, err := api.UpdateAccessApplication(ctx, updatedSpec)
		if err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to update access application")
		}
		existingaccessApp = &accessapp
		saasSecretReconciled = false

		if !app.IsSaaS() {
			err = r.ReconcileStatus(ctx, &accessapp, app, nil, "", "")
			if err != nil {
				return ctrl.Result{}, errors.Wrap(err, "issue updating status")
			}
		}
	}

	if app.IsSaaS() && existingaccessApp != nil && !saasSecretReconciled {
		secretRef, issuer, discoveryURL, err := r.ReconcileSaaSSecret(ctx, api, app, existingaccessApp, existingSecret, saasClientSecret)
		if err != nil {
			return ctrl.Result{}, errors.Wrap(err, "unable to reconcile SaaS secret")
		}
		if err = r.ReconcileStatus(ctx, existingaccessApp, app, secretRef, issuer, discoveryURL); err != nil {
			return ctrl.Result{}, errors.Wrap(err, "issue updating status")
		}
	}

	currentPolicies, err := api.AccessPolicies(ctx, app.Status.AccessApplicationID)
	currentPolicies.SortByPrecidence()
	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "unable get access policies")
	}

	if err := apService.PopulateAccessPolicyReferences(ctx, services.ToAccessPolicyList(app.Spec.Policies)); err != nil {
		_, err = controllerutil.CreateOrPatch(ctx, r.Client, app, func() error {
			meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{Type: statusDegrated, Status: metav1.ConditionFalse, Reason: "InvalidReference", Message: err.Error()})

			return nil
		})

		log.Info("failed to update access policies")

		if err != nil {
			return ctrl.Result{}, errors.Wrap(err, "Failed to update CloudflareAccessApplication status")
		}

		// don't requeue
		return ctrl.Result{}, nil
	}
	expectedPolicies := app.Spec.Policies.ToCloudflare()
	expectedPolicies.SortByPrecidence()

	err = r.ReconcilePolicies(ctx, api, app, currentPolicies, expectedPolicies)
	if err != nil {
		return ctrl.Result{}, errors.Wrap(err, "unable to reconcile access policies")
	}

	if _, err = controllerutil.CreateOrPatch(ctx, r.Client, app, func() error {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{Type: statusAvailable, Status: metav1.ConditionTrue, Reason: "Reconciling", Message: "App Reconciled Successfully"})

		return nil
	}); err != nil {
		return ctrl.Result{}, errors.Wrap(err, "Failed to update CloudflareAccessApplication status")
	}

	return ctrl.Result{}, nil
}

// ReconcileSaaSSecret ensures the owned Kubernetes Secret for a SaaS OIDC application is up to date.
func (r *CloudflareAccessApplicationReconciler) ReconcileSaaSSecret(
	ctx context.Context,
	api *cfapi.API,
	app *v1alpha1.CloudflareAccessApplication,
	cfApp *cftypes.AccessApplication,
	existingSecret *corev1.Secret,
	clientSecret string,
) (*v1alpha1.SaaSSecretRef, string, string, error) {
	log := logger.FromContext(ctx).WithName("CloudflareAccessApplicationController::ReconcileSaaSSecret")

	tmpl := app.Spec.SaaSApp.SecretTemplate
	clientIDKey := tmpl.EffectiveClientIDKey()
	clientSecretKey := tmpl.EffectiveClientSecretKey()
	issuerKey := tmpl.EffectiveIssuerKey()
	discoveryURLKey := tmpl.EffectiveDiscoveryURLKey()
	const appIDKey = "applicationId"

	var clientID string
	var publicKey string
	if cfApp.SaaSApp != nil {
		clientID = cfApp.SaaSApp.ClientID
		publicKey = cfApp.SaaSApp.PublicKey
	}
	if clientID == "" && existingSecret != nil {
		oldKey := existingSecret.Annotations[v1alpha1.AnnotationClientIDKey]
		if oldKey == "" {
			oldKey = clientIDKey
		}
		clientID = string(existingSecret.Data[oldKey])
	}

	var issuer, discoveryURL, authorizationEndpoint, tokenEndpoint, jwksEndpoint, userinfoEndpoint string
	authDomain, err := api.GetOrganizationAuthDomain(ctx)
	if err != nil {
		log.Info("unable to fetch Zero Trust organization auth domain; omitting OIDC endpoint URLs", "error", err.Error())
	} else if authDomain != "" && clientID != "" {
		issuer = fmt.Sprintf("https://%s/cdn-cgi/access/sso/oidc/%s", authDomain, clientID)
		discoveryURL = issuer + "/.well-known/openid-configuration"
		authorizationEndpoint = issuer + "/authorization"
		tokenEndpoint = issuer + "/token"
		jwksEndpoint = issuer + "/jwks"
		userinfoEndpoint = issuer + "/userinfo"
	}

	secretNamespacedName := types.NamespacedName{
		Namespace: app.Namespace,
		Name:      app.Name,
	}
	if tmpl.Name != "" {
		secretNamespacedName.Name = tmpl.Name
	}

	var secretToDelete *corev1.Secret
	if existingSecret != nil && !existingSecret.CreationTimestamp.IsZero() && secretNamespacedName.Name != existingSecret.Name {
		secretToDelete = existingSecret
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretNamespacedName.Name,
			Namespace: secretNamespacedName.Namespace,
		},
	}

	secretAnnotations := map[string]string{
		v1alpha1.AnnotationClientIDKey:      clientIDKey,
		v1alpha1.AnnotationClientSecretKey:  clientSecretKey,
		v1alpha1.AnnotationApplicationIDKey: appIDKey,
		v1alpha1.AnnotationIssuerKey:        issuerKey,
		v1alpha1.AnnotationDiscoveryURLKey:  discoveryURLKey,
	}
	for k, v := range tmpl.Annotations {
		if _, exists := secretAnnotations[k]; !exists {
			secretAnnotations[k] = v
		}
	}

	secretLabels := map[string]string{
		v1alpha1.LabelOwnedBy:     app.Name,
		v1alpha1.LabelOwnedByKind: app.GetType(),
	}
	for k, v := range tmpl.Labels {
		if _, exists := secretLabels[k]; !exists {
			secretLabels[k] = v
		}
	}

	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, secret, func() error {
		secret.SetLabels(secretLabels)
		secret.SetAnnotations(secretAnnotations)

		data := map[string][]byte{
			clientIDKey:     []byte(clientID),
			clientSecretKey: []byte(clientSecret),
			appIDKey:        []byte(cfApp.ID),
		}
		if issuer != "" {
			data[issuerKey] = []byte(issuer)
		}
		if discoveryURL != "" {
			data[discoveryURLKey] = []byte(discoveryURL)
		}
		if authorizationEndpoint != "" {
			data["authorizationEndpoint"] = []byte(authorizationEndpoint)
		}
		if tokenEndpoint != "" {
			data["tokenEndpoint"] = []byte(tokenEndpoint)
		}
		if jwksEndpoint != "" {
			data["jwksEndpoint"] = []byte(jwksEndpoint)
		}
		if userinfoEndpoint != "" {
			data["userinfoEndpoint"] = []byte(userinfoEndpoint)
		}
		if publicKey != "" {
			data["publicKey"] = []byte(publicKey)
		}
		secret.Data = data

		if err := ctrl.SetControllerReference(app, secret, r.Scheme); err != nil {
			return errors.Wrap(err, "unable to set secret owner reference")
		}

		return nil
	})
	if err != nil {
		return nil, "", "", errors.Wrap(err, "Failed to create/update SaaS Secret")
	}
	if op == controllerutil.OperationResultCreated {
		log.Info("created SaaS secret", "secret", secret.Name)
	} else if op == controllerutil.OperationResultUpdated {
		log.Info("updated SaaS secret", "secret", secret.Name)
	}

	if secretToDelete != nil {
		if err := r.Client.Delete(ctx, secretToDelete); err != nil && !k8serrors.IsNotFound(err) {
			log.Error(err, "failed to remove old SaaS secret", "secret", secretToDelete.Name)
		} else {
			log.Info("removed old SaaS secret", "secret", secretToDelete.Name)
		}
	}

	secretRef := &v1alpha1.SaaSSecretRef{
		LocalObjectReference: corev1.LocalObjectReference{
			Name: secret.Name,
		},
		ClientIDKey:     clientIDKey,
		ClientSecretKey: clientSecretKey,
		IssuerKey:       issuerKey,
		DiscoveryURLKey: discoveryURLKey,
	}

	return secretRef, issuer, discoveryURL, nil
}

// nolint:dupl
func (r *CloudflareAccessApplicationReconciler) ReconcileStatus(
	ctx context.Context,
	cfApp *cftypes.AccessApplication,
	k8sApp *v1alpha1.CloudflareAccessApplication,
	secretRef *v1alpha1.SaaSSecretRef,
	issuer string,
	discoveryURL string,
) error {
	if cfApp == nil {
		return nil
	}

	var clientID string
	if cfApp.SaaSApp != nil {
		clientID = cfApp.SaaSApp.ClientID
	}

	if !k8sApp.IsSaaS() && k8sApp.Status.AccessApplicationID != "" {
		return nil
	}

	needsUpdate := k8sApp.Status.AccessApplicationID != cfApp.ID
	if k8sApp.IsSaaS() {
		if (clientID != "" && k8sApp.Status.ClientID != clientID) ||
			(issuer != "" && k8sApp.Status.Issuer != issuer) ||
			(discoveryURL != "" && k8sApp.Status.DiscoveryURL != discoveryURL) ||
			(secretRef != nil && !reflect.DeepEqual(k8sApp.Status.SecretRef, secretRef)) {
			needsUpdate = true
		}
	}
	if !needsUpdate {
		return nil
	}

	app := k8sApp.DeepCopy()

	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, app, func() error {
		app.Status.AccessApplicationID = cfApp.ID
		if cfApp.CreatedAt != nil {
			app.Status.CreatedAt = metav1.NewTime(*cfApp.CreatedAt)
		}
		if cfApp.UpdatedAt != nil {
			app.Status.UpdatedAt = metav1.NewTime(*cfApp.UpdatedAt)
		}
		if app.IsSaaS() {
			if clientID != "" {
				app.Status.ClientID = clientID
			}
			if issuer != "" {
				app.Status.Issuer = issuer
			}
			if discoveryURL != "" {
				app.Status.DiscoveryURL = discoveryURL
			}
			if secretRef != nil {
				app.Status.SecretRef = secretRef
			}
		}

		return nil
	}); err != nil {
		return errors.Wrap(err, "Failed to update CloudflareAccessApplication status")
	}

	// CreateOrPatch re-fetches the object from k8s which removes any changes we've made that override them
	// so thats why we re-apply these settings again on the original object;
	k8sApp.Status = app.Status

	return nil
}

//nolint:gocognit,cyclop,gocyclo
func (r *CloudflareAccessApplicationReconciler) ReconcilePolicies(ctx context.Context, api *cfapi.API, app *v1alpha1.CloudflareAccessApplication, current, expected cfcollections.AccessPolicyCollection) error {
	log := logger.FromContext(ctx)

	allReusable := true
	for _, p := range current {
		if !p.Reusable {
			allReusable = false

			break
		}
	}

	allEqual := len(current) == len(expected)
	if allEqual {
		for i := range expected {
			if !cfcollections.AccessPoliciesEqual(&current[i], &expected[i]) {
				allEqual = false

				break
			}
		}
	}

	if allReusable && allEqual {
		return nil
	}

	migratedLegacy := false
	for i := range current {
		if !current[i].Reusable {
			migratedLegacy = true
			if i < len(expected) {
				log.Info("migrating legacy application policy to reusable policy", "policyId", current[i].ID, "policyName", current[i].Name, "domain", app.Spec.Domain)
				if err := api.MakeAccessPolicyReusable(ctx, app.Status.AccessApplicationID, current[i].ID); err == nil {
					current[i].Reusable = true
				} else {
					log.Info("make_reusable fallback: replacing legacy application policy", "policyId", current[i].ID, "reason", err.Error())
					if delErr := api.DeleteLegacyApplicationPolicy(ctx, app.Status.AccessApplicationID, current[i].ID); delErr != nil && !cfapi.IsNotFoundError(delErr) {
						return errors.Wrap(delErr, "unable to delete legacy application policy during migration")
					}
					current[i].ID = ""
				}
			} else {
				log.Info("deleting excess legacy application policy", "policyId", current[i].ID, "policyName", current[i].Name, "domain", app.Spec.Domain)
				if err := api.DeleteLegacyApplicationPolicy(ctx, app.Status.AccessApplicationID, current[i].ID); err != nil && !cfapi.IsNotFoundError(err) {
					return errors.Wrap(err, "unable to delete excess legacy application policy")
				}
				current[i].ID = ""
			}
		}
	}

	currentReusableIDs := make([]string, 0, len(current))
	for _, p := range current {
		if p.Reusable && p.ID != "" {
			currentReusableIDs = append(currentReusableIDs, p.ID)
		}
	}

	desiredPolicyIDs := make([]string, 0, len(expected))
	for i := range expected {
		exp := expected[i]
		exp.Precedence = i + 1

		if i < len(current) && current[i].Reusable && current[i].ID != "" {
			if !cfcollections.AccessPolicyContentEqual(&current[i], &exp) {
				polInfo, err := api.GetAccessPolicy(ctx, current[i].ID)
				if err == nil && polInfo.AppCount <= 1 {
					exp.ID = current[i].ID
					log.Info("accesspolicy is changed - updating...", "policyId", exp.ID, "policyName", exp.Name, "domain", app.Spec.Domain)
					if _, err = api.UpdateAccessPolicy(ctx, exp); err != nil {
						return errors.Wrap(err, "Unable to update access policy")
					}
					desiredPolicyIDs = append(desiredPolicyIDs, current[i].ID)

					continue
				}

				if err != nil && !cfapi.IsNotFoundError(err) {
					return errors.Wrap(err, "Unable to inspect access policy")
				}

				log.Info("creating dedicated reusable accesspolicy...", "policyName", exp.Name, "domain", app.Spec.Domain)
				created, createErr := api.CreateAccessPolicy(ctx, exp)
				if createErr != nil {
					return errors.Wrap(createErr, "Unable to create access policy")
				}
				desiredPolicyIDs = append(desiredPolicyIDs, created.ID)

				continue
			}

			desiredPolicyIDs = append(desiredPolicyIDs, current[i].ID)

			continue
		}

		log.Info("accesspolicy is missing - creating...", "policyName", exp.Name, "domain", app.Spec.Domain)
		created, err := api.CreateAccessPolicy(ctx, exp)
		if err != nil {
			return errors.Wrap(err, "Unable to create access policy")
		}
		desiredPolicyIDs = append(desiredPolicyIDs, created.ID)
	}

	precedencesChanged := false
	if len(current) == len(expected) {
		for i := range expected {
			if current[i].Precedence != i+1 {
				precedencesChanged = true

				break
			}
		}
	}

	if migratedLegacy || precedencesChanged || !reflect.DeepEqual(currentReusableIDs, desiredPolicyIDs) {
		if _, err := api.SetAccessApplicationPolicies(ctx, app.ToCloudflare(), desiredPolicyIDs); err != nil {
			return errors.Wrap(err, "Unable to link access policies to application")
		}
	}

	desiredSet := make(map[string]struct{}, len(desiredPolicyIDs))
	for _, id := range desiredPolicyIDs {
		desiredSet[id] = struct{}{}
	}

	for _, curPol := range current {
		if curPol.Reusable && curPol.ID != "" {
			if _, stillUsed := desiredSet[curPol.ID]; !stillUsed {
				polInfo, err := api.GetAccessPolicy(ctx, curPol.ID)
				if err != nil {
					if cfapi.IsNotFoundError(err) {
						continue
					}

					return errors.Wrap(err, "Unable to check removed access policy")
				}

				if polInfo.AppCount == 0 {
					log.Info("accesspolicy is removed - deleting...", "policyId", curPol.ID, "policyName", curPol.Name, "domain", app.Spec.Domain)
					if err := api.DeleteAccessPolicy(ctx, curPol.ID); err != nil && !cfapi.IsNotFoundError(err) {
						return errors.Wrap(err, "Unable to delete access policy")
					}
				}
			}
		}
	}

	return nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *CloudflareAccessApplicationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	//nolint:wrapcheck
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.CloudflareAccessApplication{}, builder.WithPredicates(predicate.Or(
			predicate.GenerationChangedPredicate{},
			predicate.Funcs{
				UpdateFunc: func(e event.UpdateEvent) bool {
					return e.ObjectOld != nil && e.ObjectNew != nil &&
						e.ObjectOld.GetDeletionTimestamp().IsZero() &&
						!e.ObjectNew.GetDeletionTimestamp().IsZero()
				},
			},
		))).
		Owns(&corev1.Secret{}).
		Complete(r)
}
