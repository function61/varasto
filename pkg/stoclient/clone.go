package stoclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/function61/gokit/net/http/ezhttp"
	"github.com/function61/gokit/os/osutil"
	"github.com/function61/varasto/pkg/stateresolver"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/function61/varasto/pkg/stoutils"
)

func clone(
	ctx context.Context,
	collectionID string,
	revisionID string,
	parentDir string,
	dirName string,
) error {
	clientConfig, err := ReadConfig()
	if err != nil {
		return err
	}

	collection, err := clientConfig.Client().FetchCollectionMetadata(ctx, collectionID)
	if err != nil {
		return err
	}

	if dirName == "" {
		dirName = collection.Name
	}

	return cloneCollection(ctx, filepath.Join(parentDir, dirName), revisionID, collection)
}

func cloneCollectionExistingDir(
	ctx context.Context,
	path string,
	revisionID string,
	collection *stotypes.Collection,
) error {
	if err := assertStatefileNotExists(path); err != nil {
		return err
	}

	if revisionID == "" {
		revisionID = collection.Head
	}

	if err := (&workdirLocation{
		path: path,
		manifest: &BupManifest{
			ChangesetID: revisionID,
			Collection:  *collection,
		},
	}).SaveToDisk(); err != nil {
		return err
	}

	// now that properly initialized manifest was saved to disk (= bootstrapped),
	// reload it back from disk in a normal fashion
	wd, err := NewWorkdirLocation(path)
	if err != nil {
		return err
	}

	state, err := stateresolver.ComputeStateAt(*collection, wd.manifest.ChangesetID)
	if err != nil {
		return err
	}

	for _, file := range state.Files() {
		if err := cloneOneFile(ctx, wd, file); err != nil {
			return err
		}
	}

	return nil
}

// used both by collection create and collection download
func cloneCollection(
	ctx context.Context,
	path string,
	revisionID string,
	collection *stotypes.Collection,
) error {
	// init this in "hack mode" (i.e. statefile not being read to memory). as soon as we
	// manage to write the statefile to disk, use normal procedure to init wd
	halfBakedWd := &workdirLocation{
		path: path,
	}

	dirAlreadyExists, err := osutil.Exists(halfBakedWd.Join("/"))
	if err != nil {
		return err
	}

	if dirAlreadyExists {
		return errors.New("dir-to-clone-to already exists")
	}

	if err := os.Mkdir(halfBakedWd.Join("/"), 0700); err != nil {
		return err
	}

	return cloneCollectionExistingDir(ctx, path, revisionID, collection)
}

func (c *Client) DownloadOneFile(
	ctx context.Context,
	collectionID string,
	file stotypes.File,
	destination io.Writer,
) error {
	for _, chunkDigest := range file.BlobRefs {
		blobRef, err := stotypes.BlobRefFromHex(chunkDigest)
		if err != nil {
			return err
		}

		childCtx, cancel := context.WithTimeout(ctx, 15*time.Second)

		verifiedBody, closeBody, err := DownloadChunk(childCtx, *blobRef, collectionID, c.conf)
		if err != nil {
			cancel()
			return err
		}

		if _, err := io.Copy(destination, verifiedBody); err != nil {
			cancel()
			closeBody()
			return err
		}

		cancel()

		closeBody()
	}

	return nil
}

func cloneOneFile(ctx context.Context, wd *workdirLocation, file stotypes.File) error {
	log.Printf("Downloading %s", file.Path)

	filename := wd.Join(file.Path)
	filenameTemp := filename + ".temp"

	// does not error if already exists
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return err
	}

	fileHandle, err := os.Create(filenameTemp)
	if err != nil {
		return err
	}
	defer fileHandle.Close() // double close intentional

	if err := New(wd.clientConfig).DownloadOneFile(ctx, wd.manifest.Collection.ID, file, fileHandle); err != nil {
		return err
	}

	if err := fileHandle.Close(); err != nil { // need this here for Chtimes()
		return err
	}

	if err := os.Chtimes(filenameTemp, time.Now(), file.Modified); err != nil {
		return err
	}

	return os.Rename(filenameTemp, filename)
}

// if collection doesn't exist: os.IsNotExist(err) will return true
func (c *Client) FetchCollectionMetadata(
	ctx context.Context,
	id string,
) (*stotypes.Collection, error) {
	ctx, cancel := context.WithTimeout(ctx, ezhttp.DefaultTimeout10s)
	defer cancel()

	collection := &stotypes.Collection{}
	if _, err := ezhttp.Get(
		ctx,
		c.conf.URLBuilder().GetCollection(id),
		ezhttp.AuthBearer(c.conf.AuthToken),
		ezhttp.RespondsJSONDisallowUnknownFields(collection),
		ezhttp.Client(c.conf.HTTPClient()),
	); err != nil {
		return nil, fmt.Errorf("FetchCollectionMetadata(%s): %w", id, translate404ToFSErrNotExist(err))
	}

	return collection, nil
}

// verifies chunk integrity on-the-fly
func DownloadChunk(ctx context.Context, ref stotypes.BlobRef, collectionID string, clientConfig ClientConfig) (io.Reader, func(), error) {
	chunkDataRes, err := ezhttp.Get(
		ctx,
		clientConfig.URLBuilder().DownloadBlob(ref.AsHex(), collectionID),
		ezhttp.AuthBearer(clientConfig.AuthToken),
		ezhttp.Client(clientConfig.HTTPClient()))
	if err != nil {
		return nil, func() {}, err
	}

	return stoutils.BlobHashVerifier(chunkDataRes.Body, ref), func() { chunkDataRes.Body.Close() }, nil
}
