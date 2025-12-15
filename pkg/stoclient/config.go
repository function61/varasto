package stoclient

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/function61/eventkit/httpcommandclient"
	"github.com/function61/gokit/encoding/jsonfile"
	"github.com/function61/gokit/net/http/ezhttp"
	"github.com/function61/gokit/os/osutil"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/spf13/cobra"
)

type Client struct {
	conf ClientConfig
}

func New(conf ClientConfig) *Client {
	return &Client{conf}
}

func (c *Client) Config() ClientConfig {
	return c.conf
}

type ClientConfig struct {
	ServerAddr                string `json:"server_addr"` // example: "https://localhost"
	AuthToken                 string `json:"auth_token"`
	FuseMountPath             string `json:"fuse_mount_path"`
	TLSInsecureSkipValidation bool   `json:"tls_insecure_skip_validation"`
}

// TODO: this should be temporary
func (c *ClientConfig) Client() *Client {
	return New(*c)
}

func (c *ClientConfig) CommandClient() *httpcommandclient.Client {
	return httpcommandclient.New(c.ServerAddr+"/command/", c.AuthToken, c.HTTPClient())
}

func (c *ClientConfig) URLBuilder() *stoservertypes.RestClientUrlBuilder {
	return stoservertypes.NewRestClientUrlBuilder(c.ServerAddr)
}

func (c *ClientConfig) HTTPClient() *http.Client {
	client := http.DefaultClient

	if c.TLSInsecureSkipValidation {
		client = ezhttp.InsecureTlsClient
	}

	return client
}

func WriteConfig(conf *ClientConfig) error {
	confPath, err := ConfigFilePath()
	if err != nil {
		return err
	}

	return WriteConfigWithPath(conf, confPath)
}

// used by bootstrap
func WriteConfigWithPath(conf *ClientConfig, confPath string) error {
	return jsonfile.Write(confPath, conf)
}

func ReadConfig() (*ClientConfig, error) {
	confPath, err := ConfigFilePath()
	if err != nil {
		//nolint:staticcheck // capitalization in error message ok here
		return nil, fmt.Errorf("Varasto client config: %v", err)
	}

	conf := &ClientConfig{}
	if err := jsonfile.ReadDisallowUnknownFields(confPath, conf); err != nil {
		return nil, fmt.Errorf("Varasto client config: %w", err)
	}

	if strings.HasSuffix(conf.ServerAddr, "/") {
		//nolint:staticcheck // capitalization in error message ok here
		return nil, fmt.Errorf(
			"Varasto client config: server_addr must not end in '/'; got %s",
			conf.ServerAddr)
	}

	return conf, nil
}

// returns ~/.config/varasto/varastoclient-config.json
func ConfigFilePath() (string, error) {
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("ConfigFilePath: %w", err)
	}

	return filepath.Join(userConfigDir, "varasto", "client-config.json"), nil
}

func configEntrypoint() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Client configuration file management",
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "init [serverAddr] [authToken] [fuseMountPath]",
		Short: "Initialize configuration (helps writing JSON file)",
		Long: `	serverAddr looks like https://localhost
	authToken looks like dTPM59uxWm_uloW4...
	fuseMountPath looks like /mnt/varasto/stofuse OR leave it as empty ("")`,
		Args: cobra.ExactArgs(3),
		RunE: func(_ *cobra.Command, args []string) error {
			serverAddr := args[0]
			authToken := args[1]
			fuseMountPath := args[2]

			confPath, err := ConfigFilePath()
			if err != nil {
				return err
			}

			if err := os.MkdirAll(filepath.Dir(confPath), 0700); err != nil {
				return err
			}

			exists, err := osutil.Exists(confPath)
			if err != nil {
				return err
			}

			if exists {
				return fmt.Errorf("config file '%s' already exists", confPath)
			}

			return WriteConfig(&ClientConfig{
				ServerAddr:    serverAddr,
				AuthToken:     authToken,
				FuseMountPath: fuseMountPath,
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "print",
		Short: "Prints path to config file & its contents",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			confPath, err := ConfigFilePath()
			if err != nil {
				return err
			}

			fmt.Printf("file: %s\n", confPath)

			file, err := os.Open(confPath)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					fmt.Printf(".. does not exist. To configure, run:\n    $ %s config init\n", os.Args[0])
					return nil
				} else {
					return err
				}
			}
			defer file.Close()

			_, err = io.Copy(os.Stdout, file)
			return err
		},
	})

	return cmd
}
