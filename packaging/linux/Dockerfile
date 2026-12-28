# Ubuntu 24.04 with what TiviLauncher needs to be built and tried without a screen:
#   docker build -t tivilauncher-linux packaging/linux
FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl gcc g++ libc6-dev pkg-config git file dpkg-dev lintian \
    libgtk-3-dev libwebkit2gtk-4.1-dev libgtk-4-dev libwebkitgtk-6.0-dev \
    gstreamer1.0-plugins-base gstreamer1.0-plugins-good gstreamer1.0-libav \
    xvfb openbox picom x11-utils x11-apps xdotool xterm imagemagick \
    mpv ffmpeg pulseaudio pulseaudio-utils dbus dbus-x11 procps \
    fonts-noto-core fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/*
# The version and the SHA-256 come from https://go.dev/dl/
ARG GO_VERSION
ARG GO_SHA256
RUN curl -fsSLo /tmp/go.tar.gz "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
    && echo "${GO_SHA256}  /tmp/go.tar.gz" | sha256sum -c - \
    && tar -C /usr/local -xzf /tmp/go.tar.gz && rm /tmp/go.tar.gz
ENV PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
RUN useradd -m tv
WORKDIR /src
