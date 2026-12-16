Vendored from [issyl0/go-improvmx](https://github.com/issyl0/go-improvmx) v0.17.0 (MIT, see
`LICENSE`), which is archived. `client.go` is that library's `main.go` without the SMTP
credential calls; `credentials.go` replaces them, adds the `is_limited` field (the "any alias"
credential), and returns HTTP errors instead of swallowing them.
