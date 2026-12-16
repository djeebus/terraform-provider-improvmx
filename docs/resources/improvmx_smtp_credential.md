# `improvmx_smtp_credential` Resource

A resource to create ImprovMX domain SMTP credentials.

The SMTP login is the full address, `<username>@<domain>`, not the bare `username`.

## Example Usage

```hcl
resource "improvmx_smtp_credential" "example" {
  domain   = "example.com"
  username = "example"
  password = var.password
}
```

An "any alias" credential, which can send as any address on the domain (the dashboard's
"Send as any alias"):

```hcl
resource "improvmx_smtp_credential" "any" {
  domain     = "example.com"
  username   = "any-alias-1"
  password   = var.password
  is_limited = false
}
```

## Argument Reference

* `domain` - (Required) Name of the domain. Changing it replaces the credential.
* `username` - (Required) Username of the SMTP sender. Changing it replaces the credential.
* `password` - (Required) Password for the SMTP sending account. Changed in place. (Will always be hidden in `plan`.)
* `is_limited` - (Optional) Whether the credential can send only as its own alias (`<username>@<domain>`). Defaults to `true`. `false` makes it an "any alias" credential, which can send as any address on the domain. Changing it replaces the credential.

## Import

```
terraform import improvmx_smtp_credential.example example.com/example
```

The password can't be read back, so the first plan after an import sets it. If the API does
not report whether the credential is limited, a plan after importing an any-alias credential
without `is_limited = false` in the config will want to replace it.

## Errors

A failed API call fails the apply with ImprovMX's HTTP status and body. Rate limiting (429) is
retried a few times, after the `Retry-After` the API gives.
