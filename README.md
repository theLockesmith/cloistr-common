# cloistr-common

Shared Go library for Cloistr services.

## Packages

### relayprefs

Relay preference discovery for Cloistr services. Users store their relay preferences as signed Nostr events (kind:30078, d-tag "cloistr-relays"). This package handles discovering those preferences through a configurable query chain.

#### Installation

```bash
go get git.aegis-hq.xyz/coldforge/cloistr-common
```

#### Usage

```go
import "git.aegis-hq.xyz/coldforge/cloistr-common/relayprefs"

// Create client from environment variables. Refuse to start on error:
// it names the missing variable.
client, err := relayprefs.NewClientFromEnv()
if err != nil {
    log.Fatal(err)
}

// Get user's relay preferences
prefs, err := client.GetRelayPrefs(ctx, userPubkey)
if err != nil {
    return err
}

// Use the relays
for _, url := range prefs.WriteRelays() {
    // Publish to this relay
}
```

#### Configuration

Configure via environment variables:

| Variable | Purpose | Example |
|----------|---------|---------|
| `DISCOVERY_INTERNAL` | Self-hosted discovery URL | `http://my-discovery:8080` |
| `RELAY_LIST` | Comma-separated relays for direct query | `wss://my-relay.com,wss://backup.com` |
| `DISCOVERY_EXTERNAL` | Third-party discovery URL | `https://some-discovery.com` |
| `USE_CLOISTR_FALLBACK` | Use Cloistr services as fallback. **Required**, `true` or `false` | `true` |
| `RELAYPREFS_CLOISTR_DISCOVERY` | Cloistr discovery URL. **Required** when fallback is `true` | `https://discover.cloistr.xyz` |
| `RELAYPREFS_CLOISTR_RELAY` | Cloistr relay URL, also the last-resort default relay. **Required** when fallback is `true` | `wss://relay.cloistr.xyz` |
| `RELAY_PREFS_CACHE_TTL` | Cache duration | `1h` (default) |

Since v0.4.0 there are no built-in Cloistr URLs. An unset required variable makes
`NewClientFromEnv` return an error naming it, so a new environment can no longer
silently talk to production.

#### Query Chain

The library queries sources in this order:

1. Local cache
2. `DISCOVERY_INTERNAL` (if configured)
3. `RELAY_LIST` (if configured) - direct relay queries
4. `DISCOVERY_EXTERNAL` (if configured)
5. `RELAYPREFS_CLOISTR_DISCOVERY` (if `USE_CLOISTR_FALLBACK=true`)
6. `RELAYPREFS_CLOISTR_RELAY` (if `USE_CLOISTR_FALLBACK=true`)

If no `cloistr-relays` event (kind:30078) is found, falls back to NIP-65 (kind:10002), then configured defaults.

#### Self-Hosting

Self-hosters can configure their own infrastructure:

```bash
# Use your own discovery service
export DISCOVERY_INTERNAL=http://my-discovery:8080

# Or query relays directly
export RELAY_LIST=wss://my-relay.com

# Disable Cloistr fallback entirely (USE_CLOISTR_FALLBACK must be set either way)
export USE_CLOISTR_FALLBACK=false
```

### platform

Unified access control, quota management, and usage tracking for Cloistr services. Supports both platform mode (shared PostgreSQL) and standalone mode (config-based).

#### Installation

```bash
go get git.aegis-hq.xyz/coldforge/cloistr-common
```

**Important:** In platform mode, you must import a PostgreSQL driver in your service:

```go
import _ "github.com/lib/pq" // or github.com/jackc/pgx/v5/stdlib
```

#### Usage

```go
import "git.aegis-hq.xyz/coldforge/cloistr-common/platform"

// Create client from environment variables
client, err := platform.NewClientFromEnv()
if err != nil {
    log.Fatal(err)
}
defer client.Close()

// Check access
if err := client.RequireAccess(ctx, pubkey); err != nil {
    return err // access denied
}

// Check quota before upload
if err := client.RequireQuota(ctx, pubkey, platform.QuotaTypeStorageBytes, fileSize); err != nil {
    return err // quota exceeded
}

// Record usage after successful operation
client.RecordUsage(ctx, pubkey, platform.QuotaTypeStorageBytes, fileSize)

// Release usage on delete
client.ReleaseUsage(ctx, pubkey, platform.QuotaTypeStorageBytes, fileSize)
```

#### Configuration

Configure via environment variables:

| Variable | Purpose | Mode |
|----------|---------|------|
| `CLOISTR_MODE` | `platform` or `standalone` | Both |
| `SERVICE_ID` | Service identifier (e.g., `blossom`) | Both |
| `DATABASE_URL` | PostgreSQL connection string | Platform |
| `WHITELIST_PUBKEYS` | Comma-separated allowed pubkeys | Standalone |
| `WHITELIST_ALLOW_ALL` | Allow all pubkeys (`true`/`false`) | Standalone |
| `ADMIN_PUBKEYS` | Comma-separated admin pubkeys | Standalone |
| `STORAGE_QUOTA_BYTES` | Per-user storage quota | Standalone |
| `SIGNING_REQUESTS_MAX` | Max signing requests per day | Standalone |

#### Modes

**Platform Mode:** Queries the shared PostgreSQL database for access control and quotas. Requires `DATABASE_URL` and uses the `has_service_access()` and `get_user_quota()` database functions.

**Standalone Mode:** Uses environment variables for configuration. Useful for self-hosted deployments without the full platform infrastructure.

#### Quota Types

| Constant | Description |
|----------|-------------|
| `QuotaTypeStorageBytes` | Storage space in bytes |
| `QuotaTypeSigningRequestsDaily` | Signing requests per day |
| `QuotaTypeEmailStorageBytes` | Email storage in bytes |

### errors

Standardized API error types following the potato-grade design format. All error responses include a machine-readable code, human-readable message, and optional retry guidance.

#### Usage

```go
import "git.aegis-hq.xyz/coldforge/cloistr-common/errors"

// Use pre-built errors
if !hasAccess {
    errors.ErrAccessDenied.WriteResponse(w)
    return
}

// Create custom errors with debug info
err := errors.BadRequest(errors.CodeInvalidInput, "invalid pubkey format").
    WithDebug("pubkey", pubkey)
err.WriteResponse(w)

// Rate limiting with retry guidance
err := errors.TooManyRequests(errors.CodeRateLimitExceeded, "rate limit exceeded", 60)
err.WriteResponse(w)
```

#### Response Format

```json
{
  "code": "STORAGE_TIMEOUT",
  "message": "Upload timed out after 30s",
  "retry_after": 60,
  "debug": {"timeout_at": "write_chunk_3"}
}
```

#### Standard Error Codes

- **Auth:** `AUTH_REQUIRED`, `AUTH_INVALID`, `ACCESS_DENIED`, `NOT_ADMIN`
- **Quota:** `QUOTA_EXCEEDED`, `STORAGE_FULL`, `RATE_LIMIT_EXCEEDED`
- **Resource:** `RESOURCE_NOT_FOUND`, `RESOURCE_EXISTS`, `RESOURCE_CONFLICT`
- **Storage:** `STORAGE_TIMEOUT`, `STORAGE_ERROR`, `UPLOAD_FAILED`
- **Validation:** `VALIDATION_FAILED`, `INVALID_INPUT`, `INVALID_PUBKEY`

### crypto

NIP-44/NIP-04 encryption and the `Signer` interface, which hides who holds the
user's key: `LocalSigner` (key in process), `NIP46Signer` (a remote signer, or
"bunker", over NIP-46), or `ClientSideSigner` (the browser does it, NIP-07).

#### NIP46Signer

```go
import "git.aegis-hq.xyz/coldforge/cloistr-common/crypto"

ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
defer cancel()
// clientSK: this service's own NIP-46 client key. Keep it stable across
// restarts; bunkers authorize a client key, and the secret may be single-use.
signer, err := crypto.ConnectNIP46Signer(ctx, clientSK,
    "bunker://<remote-signer-pubkey>?relay=wss://relay.example&secret=<secret>")
if err != nil {
    log.Fatal(err)
}
defer signer.Close()

signer.PublicKey()                    // the user's key, fetched at connect
signer.SignEvent(ctx, &evt)           // checked: right key, right event, valid signature
signer.Encrypt(ctx, crypto.SchemeNIP44, plaintext, recipientPK)
signer.Decrypt(ctx, crypto.SchemeNIP44, ciphertext, senderPK)
```

Only `bunker://` URLs are accepted (not NIP-05 names or `nostrconnect://`). A
bunker that answers with an `auth_url` challenge makes the call fail with that
URL in the error; a backend cannot open it for the user.

Errors about an invalid bunker URL do not quote any part of it. Where the
bunker's own refusal or `auth_url` repeats the secret, as plain text or
percent-encoded, it is replaced with `[redacted]`; other encodings (such as
base64) are not recognized.

### buildinfo

Serves `GET /version.json` with the build a Go service is running, so a deploy
can be proven: `{"commit","ref","pipeline","builtAt"}`, the same shape as
cloistr-space's `scripts/buildVersion.ts`, sent with `Cache-Control: no-store`.
Anything the build did not provide is reported as `unknown`, never guessed.

Three changes per service:

```go
// 1. Mount the handler.
mux.Handle("/version.json", buildinfo.Handler()) // import ".../cloistr-common/buildinfo"
```

```dockerfile
# 2. Dockerfile, in the Go builder stage: accept the CI values and link them in.
#    -require makes the build FAIL when the commit is unknown. Assign LDF first:
#    a failing $(...) inside the go build arguments would not stop the shell.
ARG CI_COMMIT_SHA CI_COMMIT_REF_NAME CI_PIPELINE_ID
RUN LDF=$(go run git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo/ldflags -require) && \
    CGO_ENABLED=0 go build -ldflags "-s -w $LDF" -o /server ./cmd/server
```

```yaml
# 3. .gitlab-ci.yml: the shared kaniko template does not pass CI variables into
#    the image build, so pass them on the build job.
build:
  extends: .kaniko-build
  variables:
    KANIKO_EXTRA_FLAGS: "--build-arg CI_COMMIT_SHA=$CI_COMMIT_SHA --build-arg CI_COMMIT_REF_NAME=$CI_COMMIT_REF_NAME --build-arg CI_PIPELINE_ID=$CI_PIPELINE_ID"
```

Write the `-X` flags by hand only if you must: Go silently ignores `-X` on a
misspelled variable. `buildinfo.Check()` returns an error when the running
binary does not know its commit, for services that also want to refuse to start.

## License

AGPL-3.0
