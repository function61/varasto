#!/bin/bash -eu

# Imports seed data to be used for testing

converter="${STO_MIGRATE_OLD_DB:-rel/sto-migrate-old-db_linux-amd64}"
"$converter" -source misc/seed-data/varasto.db -destination /tmp/varasto.db

# and client config (needed for server subsystems as well)
mkdir -p /root/.config/varasto/
cp misc/seed-data/client-config.json /root/.config/varasto/

# and also with sample data
tar -C /mnt -xf "misc/seed-data/blob-volumes.tar"
