---
page_title: "nd_web_server_certificate Resource"
description: |-
  Manage the active Nexus Dashboard HTTPS server certificate.
---

# nd_web_server_certificate (Resource)

Manages one cluster's `webServer` system certificate through the Nexus Dashboard 4.3 infrastructure API. Configure at most one instance per cluster. The provider URL must use HTTPS and identify one management endpoint directly (not a TLS-terminating proxy). Its currently served certificate and replacement must both be trusted and valid for that endpoint. Do not use `insecure = true`. Install issuer trust on Nexus Dashboard separately.

```terraform
variable "private_key_pem" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "nd_web_server_certificate" "dashboard" {
  certificate_pem    = file("${path.module}/dashboard.pem")
  private_key_pem_wo = var.private_key_pem
}
```

- `certificate_pem` (required string): one PEM leaf certificate. A new certificate triggers rotation.
- `private_key_pem_wo` (required, sensitive, write-only string): the matching unencrypted private key; Terraform 1.11 or newer. The provider encrypts the key for upload without storing the key or transport passphrase in state.

Refresh compares the leaf served by the configured endpoint; TLS or connection failures are errors, not evidence of drift. Apply adopts an already-serving matching certificate. Destroy relinquishes management without detaching or deleting any certificate. Older system certificates remain available for rollback. This resource does not configure DNS or verify other nodes behind a shared name.
