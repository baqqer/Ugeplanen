# Stage 1: Build the statically compiled Go binary.
# The builder runs on the build machine's own platform and cross-compiles
# for the target platform, so multi-arch builds don't need emulation.
# Base images are pinned by digest so every build uses exactly the same
# image; Dependabot (.github/dependabot.yml) opens a PR when a new one is out.
# Keep the Go version in step with go.mod.
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS builder

# Set by BuildKit for each platform in a multi-arch build
# (e.g. linux/arm/v7 -> TARGETOS=linux, TARGETARCH=arm, TARGETVARIANT=v7).
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

ENV CGO_ENABLED=0

WORKDIR /build

# Copy go.mod and source files
COPY go.mod ./
COPY main.go ./

# Version stamped into the binary (set by the release workflow)
ARG VERSION=dev

# Compile binary and strip debug symbols to minimize file size
RUN GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags="-w -s -X main.version=${VERSION}" -o ugeplanen main.go

# Stage 2: Create highly-optimized final runner image
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

LABEL org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.source="https://github.com/baqqer/Ugeplanen"

# Create a non-root system user and group for security
RUN addgroup -S ugeplanen && adduser -S ugeplanen -G ugeplanen

WORKDIR /app

# Copy the compiled binary and static templates. They stay owned by root, so
# the running app can't change its own code or the pages it serves.
COPY --from=builder /build/ugeplanen ./
COPY templates/ ./templates/
COPY static/ ./static/
COPY LICENSE ./

# The app may create files in /app (plan.json, its temp files and backups)
# through the group, while the sticky bit stops it from renaming or deleting
# the root-owned files above.
RUN chown root:ugeplanen /app && chmod 1775 /app

# Switch to the non-root user
USER ugeplanen

# Expose default application port
EXPOSE 9000

# Run the binary
ENTRYPOINT ["/app/ugeplanen"]
