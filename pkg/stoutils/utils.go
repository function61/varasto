package stoutils

import (
	"crypto/rand"
	"encoding/base64"
	"io"
	"path"
	"strings"

	"github.com/function61/gokit/io/hashverifyreader"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/minio/sha256-simd"
)

// this should not be called from anywhere other than DiskAccessManager and varastoclient
func BlobHashVerifier(reader io.Reader, br stotypes.BlobRef) io.Reader {
	return hashverifyreader.New(reader, sha256.New(), br.AsSha256Sum())
}

var (
	// there's gonna be lots of these
	CollectionID = longID
	DirectoryID  = longID

	// there's going to be comparatively few of these
	// (changeset IDs are unique within a collection)
	CollectionChangesetID = shortID
	VolumeMountID         = shortID
	VolumeUUID            = longID
	NodeID                = shortID

	ClientID                   = shortID
	IntegrityVerificationJobID = shortID
	ReplicationPolicyID        = shortID
	EncryptionKeyID            = longID
	KeyEncryptionKeyID         = shortID
	APIKeySecret               = cryptoLongID
)

var (
	shortID      = idGenerator{3}
	longID       = idGenerator{8} // NOTE: this has slight inefficiency as 8*1.33 is not round number
	cryptoLongID = idGenerator{32}
)

type idGenerator struct {
	byteLen int
}

func (g idGenerator) New() string {
	return g.NewWithCryptoRandReader(rand.Reader)
}

func (g idGenerator) NewWithCryptoRandReader(randReader io.Reader) string {
	bytes := make([]byte, g.byteLen)

	if _, err := io.ReadFull(randReader, bytes); err != nil {
		panic(err)
	}

	output := base64.RawURLEncoding.EncodeToString(bytes)

	// CLI arguments beginning with dash are problematic (which base64 URL variant can produce),
	// so this variant is for nice guys to make life simpler (reduces entropy very little)
	if output[0] == '-' {
		// try again. the odds should exponentially decrease for recursion level to increase
		return g.NewWithCryptoRandReader(randReader)
	}

	return output
}

func IsMaybeCompressible(filename string) bool {
	switch strings.ToLower(path.Ext(filename)) {
	case ".jpg", ".jpeg", ".gif", ".png", ".mp4", ".mkv", ".avi", ".mp3":
		return false
	default:
		return true
	}
}
