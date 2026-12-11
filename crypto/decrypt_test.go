package crypto

import (
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

const block = "AAAAAAAAAAAAAAAAAAAAAA==" // 16 zero bytes

// malformed lists payloads that neither scheme may accept or panic on.
var malformed = map[string]string{
	"empty":                  "",
	"only line breaks":       strings.Repeat("\n", 132),
	"only CRLF":              strings.Repeat("\r\n", 66),
	"version and LF":         "AgAA" + strings.Repeat("\n", 128),
	"no iv":                  block,
	"empty iv":               block + "?iv=",
	"short iv":               block + "?iv=AAAA",
	"long iv":                block + "?iv=" + "AAAAAAAAAAAAAAAAAAAAAAAA",
	"partial block":          "AAAA?iv=" + block,
	"not base64":             "%%%%?iv=" + block,
	"long but not a payload": strings.Repeat("A", 200),
}

func TestDecrypt_MalformedPayload(t *testing.T) {
	sk, _ := mustKeypair(t)
	_, peer := mustKeypair(t)
	for name, payload := range malformed {
		for _, scheme := range []Scheme{SchemeNIP04, SchemeNIP44} {
			t.Run(string(scheme)+"/"+name, func(t *testing.T) {
				if plaintext, err := decryptScheme(scheme, payload, sk, peer); err == nil || plaintext != "" {
					t.Errorf("decrypt = %q, %v; want an error", plaintext, err)
				}
			})
		}
	}
}

func TestNIP46Signer_MalformedEventsAreSkipped(t *testing.T) {
	b := newStubBunker(t)
	for _, payload := range malformed {
		b.before = append(b.before, payload)
	}
	s := connectStub(t, b)
	e := &nostr.Event{Kind: 1, Content: "x", CreatedAt: nostr.Now(), Tags: nostr.Tags{}}
	if err := s.SignEvent(testCtx(t), e); err != nil {
		t.Fatalf("SignEvent: %v", err)
	}
}

func TestNIP46Signer_DeliverSurvivesPanic(t *testing.T) {
	s := &NIP46Signer{}
	s.deliver(nil) // a nil event panics inside deliver
}

func FuzzDecrypt(f *testing.F) {
	sk, peer := strings.Repeat("11", 32), "79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798"
	for _, payload := range malformed {
		f.Add(payload)
	}
	f.Fuzz(func(t *testing.T, payload string) {
		_, _ = DecryptNIP04(payload, sk, peer)
		_, _ = DecryptNIP44(payload, sk, peer)
	})
}
