FROM golang:1.27-alpine3.23 AS build

# Lets go.mod's go line fetch a newer toolchain than the image ships.
ENV GOTOOLCHAIN=auto

RUN apk add --no-cache make tar

WORKDIR /src

# Install build-time tools (betteralign) via the Makefile so tool versions live in one
# place. Copied alone so this layer caches until the Makefile changes.
COPY Makefile ./
RUN make setup-prod

COPY go.mod go.sum ./
RUN go mod download

COPY . /src

ARG VERSION=vDEV
RUN make prod-cli VERSION=$VERSION

# glibc base so the Onyx AppImage runs (AppImages are glibc-built; alpine/musl can't run them).
FROM debian:trixie-slim

# The deps needed to fetch + extract the Onyx AppImage, and the GUI libraries Onyx links against even
# when run headless.
RUN apt-get update \
    && apt-get install -y --no-install-recommends bash ca-certificates libfontconfig1 libfreetype6 libgl1 libpangocairo-1.0-0 libpangoxft-1.0-0 libx11-6 wget \
    && rm -rf /var/lib/apt/lists/*

# Bake Onyx in. The AppImage is extracted at build time so it runs without FUSE at runtime.
# Zeroing the AppImage magic (ELF bytes 8-10) lets qemu/Rosetta exec it when building on arm64.
# Bumping the version means updating its checksum too.
ARG ONYX_VERSION=20261111
ARG ONYX_SHA256=f5a0d03c7ba30b2283008e129bfab42e0e901eb76729213fa06b45c09963f995
RUN wget -q -O /tmp/onyx.AppImage "https://github.com/mtolly/onyx/releases/download/${ONYX_VERSION}/onyx-${ONYX_VERSION}-linux-x64.AppImage" \
    && echo "${ONYX_SHA256}  /tmp/onyx.AppImage" | sha256sum -c - \
    && printf '\0\0\0' | dd of=/tmp/onyx.AppImage bs=1 seek=8 count=3 conv=notrunc 2>/dev/null \
    && chmod +x /tmp/onyx.AppImage \
    && cd /opt && /tmp/onyx.AppImage --appimage-extract \
    && mv /opt/squashfs-root /opt/onyx \
    && rm /tmp/onyx.AppImage

# The app reads this to locate the bundled Onyx (see internal/logic/onyx.go).
ENV CMM_ONYX_PATH=/opt/onyx/AppRun

# Everything the app persists (database, logs, default archive dirs) lives under ~/.config,
# so pointing HOME at the volume keeps all of it across container recreation.
ENV HOME=/data
RUN useradd --system --uid 1000 --home-dir /data cmm \
    && mkdir -p /data \
    && chown cmm /data
VOLUME /data

# Song folders mounted in must be writable by this UID.
USER 1000

COPY --from=build /src/bin/cli /usr/bin/cmm

WORKDIR /data

EXPOSE 3344

ENTRYPOINT ["cmm"]

CMD ["serve"]
