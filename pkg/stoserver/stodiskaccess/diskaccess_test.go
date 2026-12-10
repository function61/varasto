package stodiskaccess

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // not used in cryptographic context
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/function61/gokit/testing/assert"
	"github.com/function61/varasto/pkg/blobstore"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/minio/sha256-simd"
)

var (
	sha256OfQuickBrownFox = "d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592"
	rootEncryptionKeyA    = []byte{0x81, 0x56, 0x65, 0x57, 0x2b, 0xdf, 0x5e, 0xdd, 0x1e, 0xe9, 0xcd, 0xca, 0xba, 0xe3, 0x98, 0x2d, 0xf9, 0x07, 0xa2, 0x72, 0xb1, 0x7d, 0xc6, 0xa6, 0x08, 0x96, 0x07, 0x8f, 0xdd, 0x33, 0x40, 0xbe}
	rootEncryptionKeyB    = []byte{0x82, 0x56, 0x65, 0x57, 0x2b, 0xdf, 0x5e, 0xdd, 0x1e, 0xe9, 0xcd, 0xca, 0xba, 0xe3, 0x98, 0x2d, 0xf9, 0x07, 0xa2, 0x72, 0xb1, 0x7d, 0xc6, 0xa6, 0x08, 0x96, 0x07, 0x8f, 0xdd, 0x33, 0x40, 0xbe}
)

type testDBAccess struct {
	rootEncryptionKey []byte
	metaStore         map[string]*BlobMeta
}

var _ MetadataStore = (*testDBAccess)(nil)

func (t *testDBAccess) QueryBlobExists(ref stotypes.BlobRef) (bool, error) {
	_, exists := t.metaStore[ref.AsHex()]
	return exists, nil
}

func (t *testDBAccess) QueryCollectionEncryptionKeyForNewBlobs(collID string) (string, []byte, error) {
	// for ease of testing, we'll derive each blob's encryption key by xor'ing root
	// encryption key and blob's sha256. this would not be kosher for production!
	collIDHashed := sha256.Sum256([]byte(collID))
	return collID, xorSlices(collIDHashed[:], t.rootEncryptionKey), nil
}

func (t *testDBAccess) QueryBlobCrc32(ref stotypes.BlobRef) ([]byte, error) {
	if meta, found := t.metaStore[ref.AsHex()]; found {
		return meta.ExpectedCrc32, nil
	}

	return nil, os.ErrNotExist
}

func (t *testDBAccess) QueryBlobMetadata(ref stotypes.BlobRef, kenvs []stotypes.KeyEnvelope) (*BlobMeta, error) {
	if meta, found := t.metaStore[ref.AsHex()]; found {
		return meta, nil
	}

	return nil, os.ErrNotExist
}

func (t *testDBAccess) WriteBlobReplicated(ref stotypes.BlobRef, volumeID int) error {
	return nil
}

func (t *testDBAccess) WriteBlobCreated(meta *BlobMeta, size int) error {
	// QueryCollectionEncryptionKeyForNewBlobs() returns collection id as encryption key id,
	// so here we can re-compute our testing encryption key by using EncryptionKeyId as collId
	_, encryptionKey, err := t.QueryCollectionEncryptionKeyForNewBlobs(meta.EncryptionKeyID)
	if err != nil {
		return err
	}

	// we monkey-patch EncryptionKey here so QueryBlobMetadata() doesn't return nil
	// EncryptionKey. really ugly.
	meta.EncryptionKey = encryptionKey

	t.metaStore[meta.Ref.AsHex()] = meta
	return nil
}

type testData struct {
	blobStorage  *testingBlobStorage
	testDBAccess *testDBAccess
	diskAccess   *Controller
}

func setupDefault() *testData {
	return setup(rootEncryptionKeyA)
}

func setup(encKey []byte) *testData {
	return setupWithCloud(encKey, false)
}

func setupCloud() *testData {
	return setupWithCloud(rootEncryptionKeyA, true)
}

func setupWithCloud(encKey []byte, isCloud bool) *testData {
	blobStorage := createVolume("2v2IQMfhcpc", 10)

	tda := &testDBAccess{
		encKey,
		map[string]*BlobMeta{}}

	diskAccess := New(tda)

	panicIfError(mountWithTechnology(1, blobStorage, diskAccess, isCloud))

	return &testData{blobStorage, tda, diskAccess}
}

func TestWriteToUnknownVolume(t *testing.T) {
	s := setupDefault()
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	err := s.diskAccess.WriteBlob(context.Background(), 2, "dummyCollId", *ref, strings.NewReader("The quick brown fox jumps over the lazy dog"), true)

	assert.Equal(t, err.Error(), "volume 2 not found")
}

func TestWriteDigestMismatch(t *testing.T) {
	s := setupDefault()
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	err := s.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader("xxx The quick brown fox jumps over the lazy dog"), true)

	assert.Equal(t, err.Error(), "hashVerifyReader: digest mismatch")
}

func TestWriteAndRead(t *testing.T) {
	contentToStore := "The quick brown fox jumps over the lazy dog"

	test := setupDefault()

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)

	// then let's try to read it

	_, err := test.diskAccess.Fetch(context.Background(), *ref, []stotypes.KeyEnvelope{}, 2)

	assert.Equal(t,
		err.Error(),
		"volume 2 not found")

	contentReader, err := test.diskAccess.Fetch(context.Background(), *ref, []stotypes.KeyEnvelope{}, 1)
	assert.Assert(t, err == nil)
	defer contentReader.Close()

	content, err := io.ReadAll(contentReader)
	assert.Ok(t, err)

	assert.Equal(t, string(content), "The quick brown fox jumps over the lazy dog")
}

func TestWriteSameFileWithTwoDifferentEncryptionKeys(t *testing.T) {
	contentToStore := "The quick brown fox jumps over the lazy dog"

	encryptedWithA := setup(rootEncryptionKeyA)
	encryptedWithB := setup(rootEncryptionKeyB)

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, encryptedWithA.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)
	assert.Assert(t, encryptedWithB.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)

	assert.Equal(t, md5Hex(encryptedWithA.blobStorage.files[sha256OfQuickBrownFox]), "9ed295ab8a5c1a4f8e759db4408dc767")
	assert.Equal(t, md5Hex(encryptedWithB.blobStorage.files[sha256OfQuickBrownFox]), "b004754ff58ef8dfcb541c97cbea54c8")
}

func TestCannotWriteSameBlobTwice(t *testing.T) {
	contentToStore := "The quick brown fox jumps over the lazy dog"

	test := setupDefault()

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)

	assert.Equal(t, md5Hex(test.blobStorage.files[sha256OfQuickBrownFox]), "9ed295ab8a5c1a4f8e759db4408dc767")

	// cannot write same blob metadata twice
	assert.Equal(
		t,
		test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true).Error(),
		"WriteBlob() already exists: d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592")
}

func TestCompressionMaybeCompressible(t *testing.T) {
	testCompressionInternal(t, true)
}

func TestCompressionNotCompressible(t *testing.T) {
	testCompressionInternal(t, false)
}

func testCompressionInternal(t *testing.T, maybeCompressible bool) {
	text := "The quick brown fox jumps over the lazy dog"
	text4x := text + text + text + text
	test := setupDefault()

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(text), maybeCompressible) == nil)

	meta, err := test.testDBAccess.QueryBlobMetadata(*ref, nil)
	assert.Ok(t, err)

	// this does not compress well
	assert.Equal(t, meta.IsCompressed, false)
	assert.Equal(t, meta.RealSize, 43)
	assert.Equal(t, meta.SizeOnDisk, 43)

	ref2, _ := stotypes.BlobRefFromHex(sha256Hex([]byte(text4x)))

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref2, strings.NewReader(text4x), maybeCompressible) == nil)

	meta, err = test.testDBAccess.QueryBlobMetadata(*ref2, nil)
	assert.Ok(t, err)

	if maybeCompressible {
		assert.Equal(t, meta.IsCompressed, true)
		assert.Equal(t, meta.RealSize, 4*43)
		assert.Equal(t, meta.SizeOnDisk, 70)
	} else {
		assert.Equal(t, !meta.IsCompressed, true)
		assert.Equal(t, meta.RealSize, 4*43)
		assert.Equal(t, meta.SizeOnDisk, 4*43)
	}

	reader, err := test.diskAccess.Fetch(context.Background(), *ref2, []stotypes.KeyEnvelope{}, 1)
	assert.Assert(t, err == nil)
	defer reader.Close()

	// test decompression
	content, err := io.ReadAll(reader)
	assert.Ok(t, err)

	assert.Equal(t, string(content), text4x)
}

func TestRoutingCost(t *testing.T) {
	/*	We'll end up with volumes and their routing costs:

		1 => 10
		2 => 30
		3 => 20
	*/
	test := setupDefault()
	panicIfError(mount(2, createVolume("6P5rgMCeGsA", 30), test.diskAccess))
	panicIfError(mount(3, createVolume("xGili5d64vw", 20), test.diskAccess))

	bestVolumeID := func(volumeIds []int) int {
		best, err := test.diskAccess.BestVolumeID(volumeIds)
		panicIfError(err)
		return best
	}

	assert.Equal(t, bestVolumeID([]int{1, 2, 3}), 1)
	assert.Equal(t, bestVolumeID([]int{1, 2}), 1)
	assert.Equal(t, bestVolumeID([]int{1, 3}), 1)
	assert.Equal(t, bestVolumeID([]int{2, 3}), 3)
	assert.Equal(t, bestVolumeID([]int{3, 1}), 1)
}

func TestReplication(t *testing.T) {
	test := setupDefault()
	firstStore := test.blobStorage

	secondBlobStore := createVolume("6P5rgMCeGsA", 10)
	panicIfError(mount(2, secondBlobStore, test.diskAccess))

	contentToStore := "The quick brown fox jumps over the lazy dog"

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)

	_, secondHasIt := secondBlobStore.files[sha256OfQuickBrownFox]

	assert.Equal(t, secondHasIt, false)

	assert.Assert(t, test.diskAccess.Replicate(context.Background(), 1, 2, *ref) == nil)

	_, secondHasIt = secondBlobStore.files[sha256OfQuickBrownFox]

	assert.Equal(t, secondHasIt, true)

	assert.Equal(t,
		bytes.Equal(firstStore.files[sha256OfQuickBrownFox], secondBlobStore.files[sha256OfQuickBrownFox]),
		true)
}

func TestTryReplicateRottenData(t *testing.T) {
	test := setupDefault()
	firstStore := test.blobStorage

	secondBlobStore := createVolume("6P5rgMCeGsA", 10)
	panicIfError(mount(2, secondBlobStore, test.diskAccess))

	contentToStore := "The quick brown fox jumps over the lazy dog"

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader(contentToStore), true) == nil)

	_, secondHasIt := secondBlobStore.files[sha256OfQuickBrownFox]

	assert.Equal(t, secondHasIt, false)

	// make bits rot
	firstStore.files[sha256OfQuickBrownFox][3] = 0xff

	assert.Equal(
		t,
		test.diskAccess.Replicate(context.Background(), 1, 2, *ref).Error(),
		"hashVerifyReader: digest mismatch")
}

func TestScrubbing(t *testing.T) {
	test := setupDefault()

	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader("The quick brown fox jumps over the lazy dog"), true) == nil)

	_, err := test.diskAccess.Scrub(context.Background(), *ref, 1)
	assert.Assert(t, err == nil)

	// now corrupt one byte on the "disk"
	test.blobStorage.files[sha256OfQuickBrownFox][10] = 0xFF

	_, err = test.diskAccess.Scrub(context.Background(), *ref, 1)
	assert.Equal(t, err.Error(), "hashVerifyReader: digest mismatch")
}

func TestScrubbingRetriesCloudRawFetchFailure(t *testing.T) {
	test := setupCloud()
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)
	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader("The quick brown fox jumps over the lazy dog"), true) == nil)

	test.blobStorage.rawFetchAttempts = 0
	test.blobStorage.rawFetchResults = []rawFetchResult{{err: errors.New("temporary read failure")}}
	_, err := test.diskAccess.Scrub(context.Background(), *ref, 1)
	assert.Assert(t, err == nil)
	assert.Assert(t, test.blobStorage.rawFetchAttempts == 2)
}

func TestScrubbingRetriesCloudDigestFailure(t *testing.T) {
	test := setupCloud()
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)
	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader("The quick brown fox jumps over the lazy dog"), true) == nil)

	test.blobStorage.rawFetchAttempts = 0
	test.blobStorage.rawFetchResults = []rawFetchResult{{content: []byte("corrupted content")}}
	_, err := test.diskAccess.Scrub(context.Background(), *ref, 1)
	assert.Assert(t, err == nil)
	assert.Assert(t, test.blobStorage.rawFetchAttempts == 2)
}

func TestScrubbingDoesNotRetryLocalRawFetchFailure(t *testing.T) {
	test := setupDefault()
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)
	assert.Assert(t, test.diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, strings.NewReader("The quick brown fox jumps over the lazy dog"), true) == nil)

	test.blobStorage.rawFetchAttempts = 0
	test.blobStorage.rawFetchResults = []rawFetchResult{{err: errors.New("temporary read failure")}}
	_, err := test.diskAccess.Scrub(context.Background(), *ref, 1)
	assert.Assert(t, err != nil)
	assert.Assert(t, test.blobStorage.rawFetchAttempts == 1)
}

func TestTryMountIncorrectVolume(t *testing.T) {
	ctx := context.Background()

	test := setupDefault()

	secondBlobStore := createVolume("6P5rgMCeGsA", 10)

	// volume is not yet initialized
	assert.Equal(
		t,
		test.diskAccess.Mount(ctx, 2, secondBlobStore.uuid, secondBlobStore, false).Error(),
		"volume descriptor not found")

	assert.Equal(t, test.diskAccess.Initialize(ctx, secondBlobStore.uuid, secondBlobStore), nil)

	// cannot re-initialize
	assert.Equal(t,
		test.diskAccess.Initialize(ctx, secondBlobStore.uuid, secondBlobStore).Error(),
		"cannot initialize because verifyOnDiskVolumeUuid: <nil>")

	// now try mounting with wrong UUID
	assert.Equal(
		t,
		test.diskAccess.Mount(ctx, 2, "wrongUuid", secondBlobStore, false).Error(),
		"unexpected volume UUID: 6P5rgMCeGsA")

	// correct UUID works
	assert.Assert(t, test.diskAccess.Mount(ctx, 2, secondBlobStore.uuid, secondBlobStore, false) == nil)
}

func TestReadOnlyBlocksBlobMutations(t *testing.T) {
	const content = "The quick brown fox jumps over the lazy dog"
	ctx := context.Background()
	test := setupDefault()
	ref, err := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)
	if err != nil {
		t.Fatal(err)
	}
	if err := test.diskAccess.WriteBlob(ctx, 1, "collection", *ref, strings.NewReader(content), true); err != nil {
		t.Fatal(err)
	}
	target := createVolume("replication-target", 20)
	if err := mount(2, target, test.diskAccess); err != nil {
		t.Fatal(err)
	}
	readOnly := New(test.testDBAccess)
	if err := readOnly.Mount(ctx, 1, test.blobStorage.uuid, blobstore.ReadOnly(test.blobStorage), false); err != nil {
		t.Fatal(err)
	}
	if err := readOnly.Mount(ctx, 2, target.uuid, blobstore.ReadOnly(target), false); err != nil {
		t.Fatal(err)
	}

	uninitialized := createVolume("uninitialized", 10)
	newContent := "a new blob"
	newRef, err := stotypes.BlobRefFromHex(sha256Hex([]byte(newContent)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		run  func() error
	}{
		{"write blob", func() error {
			return readOnly.WriteBlob(ctx, 1, "collection", *newRef, strings.NewReader(newContent), false)
		}},
		{"write unverified blob", func() error {
			return readOnly.WriteBlobNoVerify(ctx, 1, "collection", *newRef, strings.NewReader(newContent), false)
		}},
		{"replicate", func() error { return readOnly.Replicate(ctx, 1, 2, *ref) }},
		{"delete", func() error { return readOnly.Delete(ctx, *ref, 1) }},
		{"initialize volume", func() error {
			return readOnly.Initialize(ctx, uninitialized.uuid, blobstore.ReadOnly(uninitialized))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, blobstore.ErrReadOnly) {
				t.Fatalf("want ErrReadOnly, got %v", err)
			}
		})
	}

	if _, found := test.blobStorage.files[newRef.AsHex()]; found {
		t.Error("upload wrote a new blob")
	}
	if _, found := target.files[ref.AsHex()]; found {
		t.Error("replication wrote to the target")
	}
	if len(uninitialized.files) != 0 {
		t.Error("initialization wrote a volume descriptor")
	}
	if _, err := readOnly.Scrub(ctx, *ref, 1); err != nil {
		t.Fatalf("existing blob must remain intact and readable: %v", err)
	}
}

func TestWriteOversizedBlob(t *testing.T) {
	tooManyBytes := make([]byte, stotypes.BlobSize+1)

	// incorrect ref, but won't be validated before blob processing should reject oversize content
	ref, _ := stotypes.BlobRefFromHex(sha256OfQuickBrownFox)

	err := setupDefault().diskAccess.WriteBlob(context.Background(), 1, "dummyCollId", *ref, bytes.NewReader(tooManyBytes), true)
	assert.EqualString(t, err.Error(), "blob is over the size limit")
}

func TestVolumeDescriptorRef(t *testing.T) {
	assert.Equal(t, volumeDescriptorRef.AsHex(), "0000000000000000000000000000000000000000000000000000000000000000")
}

func md5Hex(input []byte) string {
	//nolint:gosec // not used in cryptographic context
	sum := md5.Sum(input)
	return hex.EncodeToString(sum[:])
}

func sha256Hex(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])
}

type testingBlobStorage struct {
	uuid             string
	files            map[string][]byte
	routingCost      int
	rawFetchResults  []rawFetchResult
	rawFetchAttempts int
}

type rawFetchResult struct {
	content []byte
	err     error
}

var _ blobstore.Driver = (*testingBlobStorage)(nil)

func mount(
	volID int,
	tbs *testingBlobStorage,
	dam *Controller,
) error {
	return mountWithTechnology(volID, tbs, dam, false)
}

func mountWithTechnology(
	volID int,
	tbs *testingBlobStorage,
	dam *Controller,
	isCloud bool,
) error {
	ctx := context.Background()

	if err := dam.Initialize(ctx, tbs.uuid, tbs); err != nil {
		return err
	}

	if err := dam.Mount(ctx, volID, tbs.uuid, tbs, isCloud); err != nil {
		return err
	}

	return nil
}

func createVolume(uuid string, routingCost int) *testingBlobStorage {
	return &testingBlobStorage{
		uuid:        uuid,
		files:       map[string][]byte{},
		routingCost: routingCost,
	}
}

func (t *testingBlobStorage) RoutingCost() int {
	return t.routingCost
}

func (t *testingBlobStorage) RawFetch(_ context.Context, ref stotypes.BlobRef) (io.ReadCloser, error) {
	t.rawFetchAttempts++
	if len(t.rawFetchResults) > 0 {
		result := t.rawFetchResults[0]
		t.rawFetchResults = t.rawFetchResults[1:]
		if result.err != nil {
			return nil, result.err
		}
		return io.NopCloser(bytes.NewReader(result.content)), nil
	}

	buf, exists := t.files[ref.AsHex()]
	if !exists {
		return nil, os.ErrNotExist
	}

	return io.NopCloser(bytes.NewReader(buf)), nil
}

func (t *testingBlobStorage) RawStore(_ context.Context, ref stotypes.BlobRef, content io.Reader) error {
	buf, err := io.ReadAll(content)
	if err != nil {
		return err
	}

	t.files[ref.AsHex()] = buf

	return nil
}

func (t *testingBlobStorage) RawDelete(ctx context.Context, ref stotypes.BlobRef) error {
	if _, has := t.files[ref.AsHex()]; !has {
		return os.ErrNotExist
	}
	delete(t.files, ref.AsHex())
	return nil
}

func xorSlices(a []byte, b []byte) []byte {
	if len(a) != len(b) {
		panic("nope")
	}

	c := make([]byte, len(a))

	for k := range a {
		c[k] = a[k] ^ b[k]
	}

	return c
}

func TestXorSlices(t *testing.T) {
	a := []byte{0x01, 0x00}
	b := []byte{0x11, 0x01}

	assert.Equal(t, bytes.Equal(xorSlices(a, b), []byte{0x10, 0x01}), true)
}

func panicIfError(err error) {
	if err != nil {
		panic(err)
	}
}
