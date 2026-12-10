package stodb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/function61/gokit/os/osutil"
	"github.com/function61/varasto/pkg/sslca"
	"github.com/function61/varasto/pkg/stoclient"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/function61/varasto/pkg/stoutils"
)

// Write the initial client config only after this call successfully seeds a fresh database.
func OpenForServer(ctx context.Context, location string) (*DB, error) {
	var client *stotypes.Client
	db, err := open(ctx, location, func(tx *Tx) error {
		var err error
		client, err = seedInitialData(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	if client != nil {
		if err := configureClientConfig(client.AuthToken); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("database initialized, but could not write client configuration: %w", err)
		}
	}
	return db, nil
}

func seedInitialData(tx *Tx) (*stotypes.Client, error) {
	// it'd be dangerous to use os.Hostname() and assume it's resolvable from clients, so
	// better leave it to the user to configure it explicitly later
	hostname := "localhost"

	privKeyPem, err := sslca.GenEcP256PrivateKeyPem()
	if err != nil {
		return nil, err
	}

	certPem, err := sslca.SelfSignedServerCert(hostname, "Varasto self-signed", privKeyPem)
	if err != nil {
		return nil, err
	}

	// if we're not inside Docker, we need to use SMART via Docker image because its
	// automation friendly JSON interface is not in mainstream OSes yet
	smartBackend := stoservertypes.SmartBackendSmartCtlViaDocker
	if maybeRunningInsideDocker() {
		// when we're in Docker, we guess we're using the official Varasto image which
		// has the exact correct version of smartctl and so we can invoke it directly
		smartBackend = stoservertypes.SmartBackendSmartCtl
	}

	newNode := &stotypes.Node{
		ID:           stoutils.NodeID.New(),
		Addr:         "https://" + hostname,
		Name:         "Primary",
		TLSCert:      string(certPem),
		SmartBackend: smartBackend,
	}

	systemClient := &stotypes.Client{
		ID:        stoutils.ClientID.New(),
		Created:   time.Now(),
		Name:      "System",
		AuthToken: stoutils.APIKeySecret.New(),
	}

	rootDir := stotypes.NewDirectory(
		"root",
		"",
		"root",
		string(stoservertypes.DirectoryTypeGeneric))
	rootDir.ReplicationPolicy = "default"

	results := []error{
		NodeRepository.Update(newNode, tx),
		DirectoryRepository.Update(rootDir, tx),
		VolumeRepository.Update(&stotypes.Volume{
			ID:         1,
			UUID:       stoutils.VolumeUUID.New(),
			Label:      "Default volume",
			Technology: string(stoservertypes.VolumeTechnologyDiskHdd),
			Quota:      1 * 1024 * 1024 * 1024,
			Zone:       "Default",
		}, tx),
		ReplicationPolicyRepository.Update(&stotypes.ReplicationPolicy{
			ID:             "default",
			Name:           "Default",
			DesiredVolumes: []int{1},
			MinZones:       1,
		}, tx),
		ClientRepository.Update(systemClient, tx),
		ScheduledJobRepository.Update(scheduledJobSeedSmartPoller(), tx),
		ScheduledJobRepository.Update(scheduledJobSeedMetadataBackup(), tx),
		ScheduledJobRepository.Update(ScheduledJobSeedVersionUpdateCheck(), tx),
		ScheduledJobRepository.Update(ScheduledJobReconcilereplicationpolicies(), tx),
		CfgNodeID.Set(newNode.ID, tx),
		CfgNodeTLSCertKey.Set(string(privKeyPem), tx),
	}

	for _, err := range results {
		if err != nil {
			return nil, err
		}
	}
	return systemClient, nil
}

func configureClientConfig(authToken string) error {
	conf := &stoclient.ClientConfig{
		ServerAddr:                "https://localhost",
		AuthToken:                 authToken,
		FuseMountPath:             "/mnt/varasto/stofuse/varasto",
		TLSInsecureSkipValidation: true, // localhost doesn't have MITM risk. Codex made good point of user changing server addr but forgetting to make this false.
	}

	confPath, err := stoclient.ConfigFilePath()
	if err != nil {
		return err
	}

	info, err := os.Lstat(confPath)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			// Docker uses a symlink to the stateful volume.
			return writeConfigToDestinationIfMissing(conf, confPath)
		}
		return nil // don't overwrite an existing client config
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(confPath), 0700); err != nil {
		return err
	}
	return stoclient.WriteConfigWithPath(conf, confPath)
}

func writeConfigToDestinationIfMissing(conf *stoclient.ClientConfig, confPath string) error {
	linkDest, err := os.Readlink(confPath)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(linkDest) {
		linkDest = filepath.Join(filepath.Dir(confPath), linkDest)
	}

	linkDestExists, err := osutil.Exists(linkDest)
	if err != nil {
		return err
	}

	if linkDestExists {
		return nil // don't overwrite
	}

	return stoclient.WriteConfigWithPath(conf, linkDest)
}

// if false, we might not be running in Docker (also any error)
// if true, we are most probably running in Docker
func maybeRunningInsideDocker() bool {
	// https://stackoverflow.com/a/20012536
	initCgroups, err := os.ReadFile("/proc/1/cgroup")
	if err != nil {
		return false
	}

	return strings.Contains(string(initCgroups), "docker")
}
