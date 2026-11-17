#!/bin/sh
# Refresh the embedded copies of ../../schemas/*.json (TestEmbeddedSchemasMatchRepository fails when they drift).
cd "$(dirname "$0")" && cp ../../../schemas/*.json files/
mkdir -p files/v2 && cp ../../../schemas/v2/*.json files/v2/
