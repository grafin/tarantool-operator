package centralized

import (
	"fmt"

	"github.com/tarantool/go-storage/v2/crypto"
	"github.com/tarantool/go-storage/v2/hasher"
	"github.com/tarantool/go-storage/v2/integrity"
	"github.com/tarantool/go-storage/v2/marshaller"
	"github.com/tarantool/go-storage/v2/namer"
)

const (
	// ConfigObjectName is the integrity object name for the full cluster config document.
	ConfigObjectName = "all"
)

// IntegrityOptions configures EE integrity publish (hash + optional signature).
type IntegrityOptions struct {
	Signer crypto.SignerVerifier
}

// NewClusterConfigCodec builds the tt-compatible legacy layout codec for config/all.
// This is the only place operator constructs integrity.Codec for centralized publish.
func NewClusterConfigCodec(opts IntegrityOptions) (*integrity.Codec[[]byte], error) {
	builder := integrity.NewCodecBuilder[[]byte]().
		WithMarshaller(marshaller.NewBytesMarshaller()).
		WithObjectLocation("config").
		WithHasher(hasher.NewSHA256Hasher()).
		WithNamer(legacyClusterNamer)
	if opts.Signer != nil {
		builder = builder.WithSignerVerifier(opts.Signer)
	}
	codec, err := builder.Build()
	if err != nil {
		return nil, fmt.Errorf("cluster config integrity codec: %w", err)
	}
	return codec, nil
}

func legacyClusterNamer(
	objectLocation string,
	hashLocs []namer.HashLocation,
	sigLocs []namer.SigLocation,
	opts ...namer.Option,
) (namer.Namer, error) {
	allOpts := append([]namer.Option{namer.LegacyHashSigLayout()}, opts...)
	return namer.New(objectLocation, hashLocs, sigLocs, allOpts...)
}
