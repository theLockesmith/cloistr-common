package crypto

import (
	"errors"

	"github.com/nbd-wtf/go-nostr/nip04"
	"github.com/nbd-wtf/go-nostr/nip44"
)

var errMalformed = errors.New("malformed payload")

// decryptNIP04 and decryptNIP44 are the only places this package calls
// go-nostr's Decrypt functions. Payloads come from other people, so a payload
// the library cannot handle must be an error, whichever version of go-nostr the
// service builds with.
func decryptNIP04(payload string, shared []byte) (string, error) {
	return guard(func() (string, error) { return nip04.Decrypt(payload, shared) })
}

func decryptNIP44(payload string, ck [32]byte) (string, error) {
	return guard(func() (string, error) { return nip44.Decrypt(payload, ck) })
}

// guard turns a panic in decrypt into errMalformed.
func guard(decrypt func() (string, error)) (plaintext string, err error) {
	defer func() {
		if recover() != nil {
			plaintext, err = "", errMalformed
		}
	}()
	return decrypt()
}
