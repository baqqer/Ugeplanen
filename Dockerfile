# Stage 1: Build the statically compiled Go binary.
# The builder runs on the build machine's own platform and cross-compiles
# for the target platform, so multi-arch builds don't need emulation.
FROM --platform=$BUILDPLATFORM golang:alpine AS builder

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
    go build -ldflags="-w -s -X main.version=${VERSION}" -o ugeplanen main.go

# Stage 2: Create highly-optimized final runner image
FROM alpine:3.21

LABEL org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.source="https://github.com/baqqer/Ugeplanen"

# Create a non-root system user and group for security
RUN addgroup -S ugeplanen && adduser -S ugeplanen -G ugeplanen

WORKDIR /app

# Copy the compiled binary and static templates
COPY --from=builder /build/ugeplanen ./
COPY templates/ ./templates/
COPY static/ ./static/
COPY LICENSE ./

# Set correct ownership on the app directory so the app can create plan.json
RUN chown -R ugeplanen:ugeplanen /app

# Switch to the non-root user
USER ugeplanen

# Expose default application port
EXPOSE 9000

# Run the binary
ENTRYPOINT ["/app/ugeplanen"]
