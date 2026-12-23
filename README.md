# crossplane-provider-remnawave

`crossplane-provider-remnawave` is a [Crossplane](https://crossplane.io/) provider
for the [Remnawave](https://remna.st/) proxy management panel. It is built with
[Upjet](https://github.com/crossplane/upjet) code generation from the
[batonogov/remnawave](https://registry.terraform.io/providers/batonogov/remnawave/latest)
Terraform provider (v1.13.1) and exposes XRM-conformant managed resources for the
Remnawave API. The Terraform provider is embedded in the provider process
(Plugin Framework): no Terraform CLI is run.

## Installation

Install the provider with Crossplane v2.x:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: crossplane-provider-remnawave
spec:
  package: ghcr.io/stasian/crossplane-provider-remnawave:v0.2.10
```

Use v0.2.10 or later. Earlier versions sent a `ConfigProfile` config to the
panel without the Reality private key or the salamander password when the
referenced Secret or its key was missing.

## Configuration

Create a credentials secret and a `ProviderConfig`. The credentials JSON keys
mirror the Terraform provider attributes: `endpoint`, `api_token`, `username`,
`password`, `insecure_skip_verify`, `proxy_headers`, `custom_headers`,
`request_timeout`. `api_token` takes precedence over `username`/`password`.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: remnawave-creds
  namespace: crossplane-system
type: Opaque
stringData:
  credentials: |
    {
      "endpoint": "https://panel.example.com",
      "api_token": "<your API token>"
    }
---
apiVersion: remnawave.m.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
  namespace: crossplane-system
spec:
  credentials:
    source: Secret
    secretRef:
      name: remnawave-creds
      namespace: crossplane-system
      key: credentials
```

Then create managed resources, e.g.:

```yaml
apiVersion: remnawave.m.crossplane.io/v1alpha1
kind: User
metadata:
  name: john-doe
  namespace: crossplane-system
spec:
  forProvider:
    username: john-doe
    trafficLimitBytes: 10737418240
    trafficLimitStrategy: MONTH
  providerConfigRef:
    name: default
    kind: ProviderConfig
```

See [`examples/`](examples/) for more.

## Resource coverage

All kinds live in the `remnawave.m.crossplane.io` group (namespaced, Crossplane
v2 style, recommended) and in `remnawave.crossplane.io` (cluster-scoped,
legacy):

| Kind | Terraform resource |
| --- | --- |
| `User` | `remnawave_user` |
| `Node` | `remnawave_node` |
| `Host` | `remnawave_host` |
| `ConfigProfile` | `remnawave_config_profile` |
| `ExternalSquad` | `remnawave_external_squad` |
| `InternalSquad` | `remnawave_internal_squad` |
| `SubscriptionTemplate` | `remnawave_subscription_template` |
| `SubscriptionSettings` | `remnawave_subscription_settings` |
| `SubpageConfig` | `remnawave_subpage_config` |
| `PanelSettings` | `remnawave_panel_settings` |
| `Snippet` | `remnawave_snippet` |
| `NodePlugin` | `remnawave_node_plugin` |
| `InfraProvider` | `remnawave_infra_provider` |
| `BillingNode` | `remnawave_billing_node` |
| `BillingHistory` | `remnawave_billing_history` |
| `APIToken` | `remnawave_api_token` |
| `Passkey` | `remnawave_passkey` |
| `UserMetadata` | `remnawave_user_metadata` |
| `NodeMetadata` | `remnawave_node_metadata` |
| `HwidDevice` | `remnawave_hwid_device` |

The imperative Terraform resources (`remnawave_node_action`,
`remnawave_user_action`, `remnawave_host_bulk_action`,
`remnawave_user_bulk_action`, `remnawave_node_bulk_action`,
`remnawave_drop_connections`) are intentionally not generated: one-shot actions
do not fit Crossplane's declarative reconcile loop.

## Secrets

Use the namespaced API (`*.remnawave.m.crossplane.io`): its `*SecretRef` fields
read Secrets of the resource's own namespace only. In the legacy cluster-scoped
API a `*SecretRef` names a Secret in any namespace, so whoever can create or
update such a resource can have the provider read any Secret it has access to.

### ConfigProfile

| Field | Secret key holds |
| --- | --- |
| `configSecretRef` | The whole Xray config as a JSON string. |
| `realityPrivateKeySecretRef` | The Reality private key, set as `realitySettings.privateKey` of every inbound that has `realitySettings`. |
| `salamanderPasswordSecretRef` | The salamander password, set as `settings.password` of every salamander mask in `streamSettings.finalmask.udp`. |

The config is always read from a Secret. The last two references only move the
Reality key and the salamander password to Secrets of their own; the config
still holds every other Xray secret: TLS certificate keys, Shadowsocks 2022 and
Trojan passwords, the WireGuard `secretKey`, outbound credentials. Do not keep
the config Secret in git in plain text (use SOPS, Sealed Secrets, External
Secrets or the like).

The provider fails the reconcile, and sends nothing to the panel, when a
reference is set but the Secret or its key is missing or empty, and when the
config has a salamander mask without a password. A Reality inbound without a
`privateKey` is only rejected when `realityPrivateKeySecretRef` is set.

### Connection secrets

`writeConnectionSecretToRef` copies every sensitive value of the resource into
the connection Secret: the full config with the Reality key for `ConfigProfile`;
`vless_uuid`, the passwords, `short_uuid` and `subscription_url` for `User`; the
OAuth2 and passkey settings for `PanelSettings`. The right to update a resource
is therefore the right to read these values: grant it as you would grant access
to the Secrets themselves.

The panel returns the token of an `APIToken` only when it is created. It is
never in `status`: the only way to get it is `writeConnectionSecretToRef` (key
`attribute.token`), set when the resource is created. Give the token the scopes
it needs, not the default `*`.

### Fields stored in plain text

`Snippet.snippet` and `NodePlugin.pluginConfig` are plain fields: their content
is stored as is in `spec` and in `status.atProvider`, and is readable by anyone
who can read the resource. Do not put outbounds with credentials or other
secrets there until these fields become Secret references.

## Development

```bash
make submodules   # initialize the build submodule
make generate     # regenerate APIs/controllers from the Terraform schema
make build        # build binaries and packages
make run          # run the controller out-of-cluster against $KUBECONFIG
```

The Terraform provider is linked into the provider binary as a Go module and
called in-process through the Terraform Plugin Framework. The Terraform CLI
(1.5.7) is used only by `make generate`, to dump the provider schema.

## Releasing

Push a `v*` tag; the [`publish`](.github/workflows/publish.yml) workflow builds
the multi-arch package and pushes it to
`ghcr.io/stasian/crossplane-provider-remnawave`.

## Report a Bug

For filing bugs, suggesting improvements, or requesting new features, please
open an [issue](https://github.com/STASiAN/crossplane-provider-remnawave/issues).

## Licensing

crossplane-provider-remnawave is under the Apache 2.0 license.
