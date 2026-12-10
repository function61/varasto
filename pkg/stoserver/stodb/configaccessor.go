package stodb

import (
	"errors"
	"fmt"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
)

type ConfigRequiredError struct {
	error
}

type ConfigAccessor struct {
	key string
}

func configAccessor(key string) *ConfigAccessor {
	return &ConfigAccessor{key}
}

func (c *ConfigAccessor) GetOptional(tx *Tx) (string, error) {
	return c.getWithRequired(false, tx)
}

// returns descriptive error message if value not set
func (c *ConfigAccessor) GetRequired(tx *Tx) (string, error) {
	return c.getWithRequired(true, tx)
}

func (c *ConfigAccessor) getWithRequired(required bool, tx *Tx) (string, error) {
	value, err := tx.q.GetConfig(tx.ctx, c.key)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}

	if value == "" && required {
		return "", &ConfigRequiredError{fmt.Errorf("config value %s not set", c.key)}
	}

	return value, nil
}

func (c *ConfigAccessor) Set(value string, tx *Tx) error {
	return tx.PutConfig(c.key, value)
}

func (tx *Tx) PutConfig(key string, value string) error {
	return tx.q.PutConfig(tx.ctx, dbsql.PutConfigParams{
		Key:   key,
		Value: value,
	})
}
