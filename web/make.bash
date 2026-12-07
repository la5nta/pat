#!/usr/bin/env bash
set -e
cd "$(dirname "$0")"

MYUID=`id -u`
MYGID=`id -g`

# Build the Docker image
echo "Building web assets with Docker..."
docker build -q --build-arg uid=${MYUID} --build-arg gid=${MYGID} -t pat-web-builder .

VOL1=pat-web-node-modules-${MYUID}
VOL2=pat-web-nvm-cache-${MYUID}

# Create named volumes for caching
docker volume create ${VOL1} >/dev/null 2>&1 || true
docker volume create ${VOL2} >/dev/null 2>&1 || true

# Run the container with volume mounts for caching and bind mount for source
if [[ "$1" == "dev" ]]; then
    echo "Starting dev server on port 8081..."
    docker run --rm -it \
        -v "$(pwd):/app" \
        -v ${VOL1}:/app/node_modules \
        -v ${VOL2}:/home/node/.nvm \
        -w /app \
        -p 8081:8081 \
        pat-web-builder \
        "nvm install && nvm use && npm install && npx webpack-dev-server --mode=development --port=8081 --host 0.0.0.0"
else
    echo "Running npm build..."
    docker run --rm \
        -v "$(pwd):/app" \
        -v ${VOL1}:/app/node_modules \
        -v ${VOL2}:/home/node/.nvm \
        -w /app \
        pat-web-builder \
        "nvm install && nvm use && npm ci && npm run production"
fi
