# Advanced Usage

## Reference other resources

We can reference other resources (ex: CloudflareServiceToken or CloudflareAccessGroup) directly from an CloudflareAccessApplicaion

ex:

Cloudflare Access Group
```yaml
apiVersion: cloudflare.zelic.io/v1alpha1
kind: CloudflareAccessGroup
metadata:
  name: accessgroup-example
  namespace: default
spec:
  name: my access group
  include:
    - emails:
      - testemail1@domain.com
      - testemail2@domain.com
```

Cloudflare Application
```yaml
apiVersion: cloudflare.zelic.io/v1alpha1
kind: CloudflareAccessApplication
metadata:
  name: domain-example
  namespace: default
spec:
  name: my application
  domain: domain.example.com
  autoRedirectToIdentity: true
  policies: 
    - name: Allow testemail1
      decision: allow
      include:
        - emails:
          - testemail3@domain.com
        - accessGroups:
            - valueFrom:
                name: accessgroup-example
                namespace: default
```

## Share Reusable Policies Across Applications

Define a standalone `CloudflareAccessReusablePolicy` and reference it from one or more `CloudflareAccessApplication` resources using `valueFrom` (or reference an externally-managed Cloudflare reusable policy UUID using `value`). Inline policies and referenced policies share the same ordered `spec.policies` list, so list order directly controls Cloudflare policy precedence.

```yaml
apiVersion: cloudflare.zelic.io/v1alpha1
kind: CloudflareAccessReusablePolicy
metadata:
  name: shared-corp-policy
  namespace: default
spec:
  name: Shared Corp Policy
  decision: allow
  sessionDuration: 12h
  include:
    - emailDomains:
        - example.com
---
apiVersion: cloudflare.zelic.io/v1alpha1
kind: CloudflareAccessApplication
metadata:
  name: app-one
  namespace: default
spec:
  name: App One
  domain: app-one.example.com
  policies:
    # Inline policy evaluated first
    - name: Bypass Healthcheck
      decision: bypass
      include:
        - ipRanges:
            - "10.0.0.0/8"
    # Shared reusable policy evaluated second (namespace is optional and defaults to app namespace)
    - valueFrom:
        name: shared-corp-policy
    # Externally-managed reusable policy ID evaluated third
    - value: "f174e90a-fafe-4643-bbbc-4a0ed4fc8415"
---
apiVersion: cloudflare.zelic.io/v1alpha1
kind: CloudflareAccessApplication
metadata:
  name: app-two
  namespace: other-namespace
spec:
  name: App Two
  domain: app-two.example.com
  policies:
    - valueFrom:
        name: shared-corp-policy
        namespace: default
```

> **Note:** Referenced reusable policies are never updated or deleted by the `CloudflareAccessApplication` controller. Deleting a `CloudflareAccessReusablePolicy` without `cloudflare.zelic.io/prevent-destroy: "true"` is blocked by its finalizer while Cloudflare reports the policy is still attached to any application (`app_count > 0`).